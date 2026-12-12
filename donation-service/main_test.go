package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

type fakePublisher struct {
	mu         sync.Mutex
	messages   []string
	attributes []sqsAttributeCarrier
	sent       chan struct{}
}

func newFakePublisher() *fakePublisher {
	return &fakePublisher{sent: make(chan struct{}, 1)}
}

func (f *fakePublisher) SendMessage(_ context.Context, in *sqs.SendMessageInput, _ ...func(*sqs.Options)) (*sqs.SendMessageOutput, error) {
	f.mu.Lock()
	f.messages = append(f.messages, *in.MessageBody)
	f.attributes = append(f.attributes, sqsAttributeCarrier(in.MessageAttributes))
	f.mu.Unlock()
	f.sent <- struct{}{}
	return &sqs.SendMessageOutput{}, nil
}

func newTestApp(t *testing.T, publisher EventPublisher) (*App, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	metrics, err := newBusinessMetrics()
	if err != nil {
		t.Fatalf("métricas: %v", err)
	}
	return &App{DB: db, SqsSvc: publisher, SqsQueueURL: "https://sqs.local/fila", Metrics: metrics}, mock
}

func TestHealth(t *testing.T) {
	app, _ := newTestApp(t, nil)
	rec := httptest.NewRecorder()

	app.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"donation-service"`) {
		t.Fatalf("corpo inesperado: %s", rec.Body.String())
	}
}

func TestCreateDonationPersistsAndPublishesEvent(t *testing.T) {
	publisher := newFakePublisher()
	app, mock := newTestApp(t, publisher)
	criadaEm := time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)

	mock.ExpectQuery("INSERT INTO donations").
		WithArgs(1, 50.0, "Maria", "APPROVED").
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow(7, criadaEm))

	body := `{"ngo_id":1,"amount":50.0,"donor_name":"Maria"}`
	rec := httptest.NewRecorder()
	app.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/donations", strings.NewReader(body)))

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, esperado 201", rec.Code)
	}
	var d Donation
	if err := json.NewDecoder(rec.Body).Decode(&d); err != nil {
		t.Fatalf("resposta inválida: %v", err)
	}
	if d.ID != 7 || d.Status != "APPROVED" {
		t.Fatalf("doação inesperada: %+v", d)
	}

	select {
	case <-publisher.sent:
	case <-time.After(2 * time.Second):
		t.Fatal("o evento não foi publicado no SQS")
	}
	if !strings.Contains(publisher.messages[0], `"donor_name":"Maria"`) {
		t.Fatalf("evento inesperado: %s", publisher.messages[0])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCreateDonationRejectsInvalidPayload(t *testing.T) {
	app, _ := newTestApp(t, nil)
	rec := httptest.NewRecorder()

	app.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/donations", strings.NewReader("{")))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, esperado 400", rec.Code)
	}
}

func TestCreateDonationReturns500WhenDatabaseFails(t *testing.T) {
	publisher := newFakePublisher()
	app, mock := newTestApp(t, publisher)
	mock.ExpectQuery("INSERT INTO donations").WillReturnError(errors.New("conexão perdida"))

	rec := httptest.NewRecorder()
	app.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/donations", strings.NewReader(`{"ngo_id":1,"amount":10,"donor_name":"Ana"}`)))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, esperado 500", rec.Code)
	}
	select {
	case <-publisher.sent:
		t.Fatal("não deveria publicar evento de uma doação que não foi salva")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestListDonations(t *testing.T) {
	app, mock := newTestApp(t, nil)
	criadaEm := time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery("SELECT id, ngo_id, amount, donor_name, status, created_at FROM donations ORDER BY id DESC LIMIT").
		WithArgs(defaultPageSize).
		WillReturnRows(sqlmock.NewRows([]string{"id", "ngo_id", "amount", "donor_name", "status", "created_at"}).
			AddRow(2, 1, 30.0, "Ana", "APPROVED", criadaEm).
			AddRow(1, 2, 50.0, "Maria", "APPROVED", criadaEm))

	rec := httptest.NewRecorder()
	app.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/donations", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200", rec.Code)
	}
	var donations []Donation
	if err := json.NewDecoder(rec.Body).Decode(&donations); err != nil {
		t.Fatalf("resposta inválida: %v", err)
	}
	if len(donations) != 2 || donations[0].ID != 2 {
		t.Fatalf("lista inesperada: %+v", donations)
	}
	if rec.Header().Get("X-Next-Before") != "" {
		t.Fatal("a última página não deveria indicar próxima página")
	}
}

func TestListDonationsPaginatesByCursor(t *testing.T) {
	app, mock := newTestApp(t, nil)
	criadaEm := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`WHERE id < \$1 ORDER BY id DESC LIMIT \$2`).
		WithArgs(100, 2).
		WillReturnRows(sqlmock.NewRows([]string{"id", "ngo_id", "amount", "donor_name", "status", "created_at"}).
			AddRow(99, 1, 30.0, "Ana", "APPROVED", criadaEm).
			AddRow(98, 2, 50.0, "Maria", "APPROVED", criadaEm))

	rec := httptest.NewRecorder()
	app.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/donations?limit=2&before=100", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200", rec.Code)
	}
	if got := rec.Header().Get("X-Next-Before"); got != "98" {
		t.Fatalf("cursor da próxima página = %q, esperado 98", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestListDonationsRejectsInvalidPagination(t *testing.T) {
	for _, query := range []string{"limit=0", "limit=201", "limit=abc", "before=-1"} {
		app, _ := newTestApp(t, nil)
		rec := httptest.NewRecorder()
		app.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/donations?"+query, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, esperado 400", query, rec.Code)
		}
	}
}

func TestDonationsRejectsOtherMethods(t *testing.T) {
	app, _ := newTestApp(t, nil)
	rec := httptest.NewRecorder()

	app.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/donations", nil))

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, esperado 405", rec.Code)
	}
}

func TestPublishedEventCarriesTheTraceContext(t *testing.T) {
	otel.SetTracerProvider(sdktrace.NewTracerProvider())
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() { otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator()) })

	publisher := newFakePublisher()
	app, _ := newTestApp(t, publisher)

	ctx, span := otel.Tracer("teste").Start(context.Background(), "POST /donations")
	traceID := span.SpanContext().TraceID().String()
	app.sendNotificationEvent(ctx, Donation{ID: 9, NgoID: 1, Amount: 30, DonorName: "Ana"})
	span.End()

	<-publisher.sent
	traceparent := publisher.attributes[0].Get("traceparent")
	if !strings.Contains(traceparent, traceID) {
		t.Fatalf("o traceparent %q não pertence ao trace %s", traceparent, traceID)
	}
}
