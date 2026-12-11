package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"go.opentelemetry.io/contrib/instrumentation/github.com/aws/aws-sdk-go-v2/otelaws"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type DonationEvent struct {
	ID        int       `json:"id"`
	NgoID     int       `json:"ngo_id"`
	Amount    float64   `json:"amount"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type QueueClient interface {
	ReceiveMessage(ctx context.Context, params *sqs.ReceiveMessageInput, optFns ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error)
	DeleteMessage(ctx context.Context, params *sqs.DeleteMessageInput, optFns ...func(*sqs.Options)) (*sqs.DeleteMessageOutput, error)
}

type Worker struct {
	Queue    QueueClient
	QueueURL string
	Metrics  *workerMetrics
	Now      func() time.Time
}

func main() {
	queueURL := os.Getenv("AWS_SQS_URL")
	region := os.Getenv("AWS_REGION")
	if queueURL == "" || region == "" {
		log.Fatal("AWS_SQS_URL e AWS_REGION são obrigatórias")
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8084"
	}

	if telemetryEnabled() {
		shutdown, err := initTelemetry(context.Background())
		if err != nil {
			log.Fatalf("Erro ao iniciar a telemetria: %v", err)
		}
		defer func() { _ = shutdown(context.Background()) }()
		log.Println("Telemetria OpenTelemetry ativada.")
	}

	metrics, err := newWorkerMetrics()
	if err != nil {
		log.Fatalf("Erro ao registrar as métricas: %v", err)
	}

	cfg, err := config.LoadDefaultConfig(context.Background(), config.WithRegion(region))
	if err != nil {
		log.Fatalf("Erro ao carregar a configuração da AWS: %v", err)
	}
	otelaws.AppendMiddlewares(&cfg.APIOptions)

	worker := &Worker{Queue: sqs.NewFromConfig(cfg), QueueURL: queueURL, Metrics: metrics, Now: time.Now}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()

	go serveHealth(port)

	log.Printf("donation-worker consumindo %s", queueName(queueURL))
	worker.Run(ctx)
	log.Println("donation-worker encerrado.")
}

func serveHealth(port string) {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"donation-worker"}`))
	})
	server := &http.Server{Addr: ":" + port, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("Erro no servidor de saúde: %v", err)
	}
}

func (w *Worker) Run(ctx context.Context) {
	for ctx.Err() == nil {
		out, err := w.Queue.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
			QueueUrl:              aws.String(w.QueueURL),
			MaxNumberOfMessages:   10,
			WaitTimeSeconds:       20,
			MessageAttributeNames: []string{"All"},
		})
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("Falha ao ler a fila: %v", err)
				time.Sleep(5 * time.Second)
			}
			continue
		}
		for _, msg := range out.Messages {
			w.Process(ctx, msg)
		}
	}
}

func (w *Worker) Process(ctx context.Context, msg types.Message) {
	parent := otel.GetTextMapPropagator().Extract(ctx, sqsAttributeCarrier(msg.MessageAttributes))
	ctx, span := otel.Tracer(instrumentationName).Start(parent, "donation-events process",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			attribute.String("messaging.system", "aws_sqs"),
			attribute.String("messaging.operation.type", "process"),
			attribute.String("messaging.destination.name", queueName(w.QueueURL)),
			attribute.String("messaging.message.id", aws.ToString(msg.MessageId)),
		),
	)
	defer span.End()

	var event DonationEvent
	if err := json.Unmarshal([]byte(aws.ToString(msg.Body)), &event); err != nil {
		w.fail(ctx, span, fmt.Errorf("evento ilegível: %w", err))
		return
	}

	span.SetAttributes(
		attribute.Int("donation.id", event.ID),
		attribute.Int("donation.ngo_id", event.NgoID),
		attribute.Float64("donation.amount", event.Amount),
	)

	log.Printf("Recibo emitido: doacao=%d ong=%d valor=%.2f", event.ID, event.NgoID, event.Amount)

	if _, err := w.Queue.DeleteMessage(ctx, &sqs.DeleteMessageInput{
		QueueUrl:      aws.String(w.QueueURL),
		ReceiptHandle: msg.ReceiptHandle,
	}); err != nil {
		w.fail(ctx, span, fmt.Errorf("falha ao confirmar o evento: %w", err))
		return
	}

	w.Metrics.receiptsIssued.Add(ctx, 1)
	if !event.CreatedAt.IsZero() {
		w.Metrics.receiptLag.Record(ctx, w.Now().Sub(event.CreatedAt).Seconds())
	}
}

func (w *Worker) fail(ctx context.Context, span trace.Span, err error) {
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
	w.Metrics.processingFailures.Add(ctx, 1)
	log.Printf("Evento não processado, voltará à fila: %v", err)
}

func queueName(queueURL string) string {
	return queueURL[strings.LastIndex(queueURL, "/")+1:]
}
