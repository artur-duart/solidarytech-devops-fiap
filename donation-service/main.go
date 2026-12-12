package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/XSAM/otelsql"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
	"go.opentelemetry.io/contrib/instrumentation/github.com/aws/aws-sdk-go-v2/otelaws"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type Donation struct {
	ID        int       `json:"id"`
	NgoID     int       `json:"ngo_id"`
	Amount    float64   `json:"amount"`
	DonorName string    `json:"donor_name"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type EventPublisher interface {
	SendMessage(ctx context.Context, params *sqs.SendMessageInput, optFns ...func(*sqs.Options)) (*sqs.SendMessageOutput, error)
}

type App struct {
	DB          *sql.DB
	SqsSvc      EventPublisher
	SqsQueueURL string
	Metrics     *businessMetrics
}

func main() {
	_ = godotenv.Load()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8082"
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL é obrigatória")
	}

	if telemetryEnabled() {
		shutdown, err := initTelemetry(context.Background())
		if err != nil {
			log.Fatalf("Erro ao iniciar a telemetria: %v", err)
		}
		defer func() { _ = shutdown(context.Background()) }()
		log.Println("Telemetria OpenTelemetry ativada.")
	}

	metrics, err := newBusinessMetrics()
	if err != nil {
		log.Fatalf("Erro ao registrar as métricas de negócio: %v", err)
	}

	db, err := otelsql.Open("pgx", dbURL, otelsql.WithAttributes(attribute.String("db.system.name", "postgresql")))
	if err != nil {
		log.Fatalf("Erro ao abrir a conexão com o banco de dados: %v", err)
	}
	if err := db.Ping(); err != nil {
		log.Fatalf("Erro ao conectar ao banco de dados: %v", err)
	}
	log.Println("Conectado ao PostgreSQL (donation-service).")
	if _, err := otelsql.RegisterDBStatsMetrics(db, otelsql.WithAttributes(attribute.String("db.system.name", "postgresql"))); err != nil {
		log.Printf("Métricas do pool de conexões indisponíveis: %v", err)
	}

	var sqsSvc EventPublisher
	queueURL := os.Getenv("AWS_SQS_URL")
	region := os.Getenv("AWS_REGION")
	if queueURL != "" && region != "" {
		cfg, err := config.LoadDefaultConfig(context.Background(), config.WithRegion(region))
		if err != nil {
			log.Fatalf("Erro ao carregar a configuração da AWS: %v", err)
		}
		otelaws.AppendMiddlewares(&cfg.APIOptions)
		sqsSvc = sqs.NewFromConfig(cfg)
		log.Println("Integração com AWS SQS ativada.")
	}

	app := &App{DB: db, SqsSvc: sqsSvc, SqsQueueURL: queueURL, Metrics: metrics}

	handler := otelhttp.NewHandler(app.Routes(), instrumentationName,
		otelhttp.WithFilter(func(r *http.Request) bool { return r.URL.Path != "/health" }),
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string { return r.Method + " " + r.URL.Path }),
	)

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("donation-service rodando na porta %s", port)
	log.Fatal(server.ListenAndServe())
}

func (a *App) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", a.HealthHandler)
	mux.HandleFunc("/donations", a.DonationHandler)
	return mux
}

func (a *App) HealthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok","service":"donation-service"}`))
}

func (a *App) DonationHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method == http.MethodPost {
		var d Donation
		if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
			http.Error(w, `{"error":"Payload inválido"}`, http.StatusBadRequest)
			return
		}

		d.Status = "APPROVED" // Simulação de gateway de pagamento
		err := a.DB.QueryRowContext(r.Context(),
			"INSERT INTO donations (ngo_id, amount, donor_name, status) VALUES ($1, $2, $3, $4) RETURNING id, created_at",
			d.NgoID, d.Amount, d.DonorName, d.Status,
		).Scan(&d.ID, &d.CreatedAt)

		if err != nil {
			log.Printf("Erro ao salvar doação: %v", err)
			http.Error(w, `{"error":"Erro interno"}`, http.StatusInternalServerError)
			return
		}

		trace.SpanFromContext(r.Context()).SetAttributes(
			attribute.Int("donation.ngo_id", d.NgoID),
			attribute.Float64("donation.amount", d.Amount),
		)
		a.Metrics.donationsCreated.Add(r.Context(), 1)
		a.Metrics.donationAmount.Record(r.Context(), d.Amount)

		if a.SqsSvc != nil {
			go a.sendNotificationEvent(context.WithoutCancel(r.Context()), d)
		}

		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(d)
		return
	}

	if r.Method == http.MethodGet {
		limit, before, err := parsePage(r)
		if err != nil {
			http.Error(w, `{"error":"Paginação inválida: limit entre 1 e `+strconv.Itoa(maxPageSize)+`, before positivo"}`, http.StatusBadRequest)
			return
		}

		var rows *sql.Rows
		if before > 0 {
			rows, err = a.DB.QueryContext(r.Context(), "SELECT id, ngo_id, amount, donor_name, status, created_at FROM donations WHERE id < $1 ORDER BY id DESC LIMIT $2", before, limit)
		} else {
			rows, err = a.DB.QueryContext(r.Context(), "SELECT id, ngo_id, amount, donor_name, status, created_at FROM donations ORDER BY id DESC LIMIT $1", limit)
		}
		if err != nil {
			http.Error(w, `{"error":"Erro interno"}`, http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		donations := []Donation{}
		for rows.Next() {
			var d Donation
			if err := rows.Scan(&d.ID, &d.NgoID, &d.Amount, &d.DonorName, &d.Status, &d.CreatedAt); err != nil {
				log.Printf("Erro ao ler doação: %v", err)
				http.Error(w, `{"error":"Erro interno"}`, http.StatusInternalServerError)
				return
			}
			donations = append(donations, d)
		}

		if len(donations) == limit {
			w.Header().Set("X-Next-Before", strconv.Itoa(donations[len(donations)-1].ID))
		}
		_ = json.NewEncoder(w).Encode(donations)
		return
	}

	http.Error(w, `{"error":"Método não permitido"}`, http.StatusMethodNotAllowed)
}

const (
	defaultPageSize = 50
	maxPageSize     = 200
)

func parsePage(r *http.Request) (int, int, error) {
	q := r.URL.Query()
	limit, before := defaultPageSize, 0
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxPageSize {
			return 0, 0, errors.New("limit fora do intervalo")
		}
		limit = n
	}
	if v := q.Get("before"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return 0, 0, errors.New("before inválido")
		}
		before = n
	}
	return limit, before, nil
}

func (a *App) sendNotificationEvent(parent context.Context, d Donation) {
	body, err := json.Marshal(d)
	if err != nil {
		log.Printf("Falha ao serializar evento SQS: %v", err)
		return
	}

	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()

	ctx, span := otel.Tracer(instrumentationName).Start(ctx, "donation-events publish",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("messaging.system", "aws_sqs"),
			attribute.String("messaging.operation.type", "send"),
			attribute.String("messaging.destination.name", queueName(a.SqsQueueURL)),
			attribute.Int("donation.id", d.ID),
		),
	)
	defer span.End()

	attributes := sqsAttributeCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, attributes)

	_, err = a.SqsSvc.SendMessage(ctx, &sqs.SendMessageInput{
		MessageBody:       aws.String(string(body)),
		QueueUrl:          aws.String(a.SqsQueueURL),
		MessageAttributes: attributes,
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "falha ao publicar o evento de doação")
		a.Metrics.eventPublishFailures.Add(ctx, 1)
		log.Printf("Falha ao despachar evento SQS: %v", err)
	}
}

func queueName(queueURL string) string {
	return queueURL[strings.LastIndex(queueURL, "/")+1:]
}
