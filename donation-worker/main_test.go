package main

import (
	"context"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

type fakeQueue struct {
	deleted []string
}

func (f *fakeQueue) ReceiveMessage(context.Context, *sqs.ReceiveMessageInput, ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error) {
	return &sqs.ReceiveMessageOutput{}, nil
}

func (f *fakeQueue) DeleteMessage(_ context.Context, in *sqs.DeleteMessageInput, _ ...func(*sqs.Options)) (*sqs.DeleteMessageOutput, error) {
	f.deleted = append(f.deleted, aws.ToString(in.ReceiptHandle))
	return &sqs.DeleteMessageOutput{}, nil
}

func newTestWorker(t *testing.T) (*Worker, *fakeQueue, *tracetest.SpanRecorder) {
	t.Helper()
	recorder := tracetest.NewSpanRecorder()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	otel.SetTextMapPropagator(propagation.TraceContext{})

	metrics, err := newWorkerMetrics()
	if err != nil {
		t.Fatalf("métricas: %v", err)
	}
	queue := &fakeQueue{}
	agora := time.Date(2026, 12, 11, 12, 0, 3, 0, time.UTC)
	return &Worker{Queue: queue, QueueURL: "https://sqs.local/123/solidarytech-donation-events", Metrics: metrics, Now: func() time.Time { return agora }}, queue, recorder
}

func TestProcessContinuesTheProducerTrace(t *testing.T) {
	worker, queue, recorder := newTestWorker(t)

	producerCtx, producer := otel.Tracer("teste").Start(context.Background(), "donation-events publish")
	attributes := sqsAttributeCarrier{}
	otel.GetTextMapPropagator().Inject(producerCtx, attributes)
	producer.End()

	worker.Process(context.Background(), types.Message{
		MessageId:         aws.String("m-1"),
		ReceiptHandle:     aws.String("r-1"),
		Body:              aws.String(`{"id":7,"ngo_id":1,"amount":50,"donor_name":"Ana","status":"APPROVED","created_at":"2026-12-11T12:00:00Z"}`),
		MessageAttributes: attributes,
	})

	if len(queue.deleted) != 1 || queue.deleted[0] != "r-1" {
		t.Fatalf("o evento processado deveria sair da fila, removidos: %v", queue.deleted)
	}
	spans := recorder.Ended()
	consumer := spans[len(spans)-1]
	if consumer.SpanContext().TraceID() != producer.SpanContext().TraceID() {
		t.Fatal("o consumidor deveria continuar o trace do produtor")
	}
	if consumer.Parent().SpanID() != producer.SpanContext().SpanID() {
		t.Fatal("o span do consumidor deveria ser filho do span de publicação")
	}
	for _, kv := range consumer.Attributes() {
		if string(kv.Key) == "donor_name" {
			t.Fatal("o nome do doador não pode entrar na telemetria")
		}
	}
}

func TestProcessKeepsUnreadableEventsInTheQueue(t *testing.T) {
	worker, queue, recorder := newTestWorker(t)

	worker.Process(context.Background(), types.Message{
		MessageId:     aws.String("m-2"),
		ReceiptHandle: aws.String("r-2"),
		Body:          aws.String("{corrompido"),
	})

	if len(queue.deleted) != 0 {
		t.Fatal("um evento ilegível não pode ser apagado; ele deve voltar à fila e seguir para a DLQ")
	}
	spans := recorder.Ended()
	if spans[len(spans)-1].Status().Description == "" {
		t.Fatal("o span deveria registrar o erro")
	}
}

func TestQueueName(t *testing.T) {
	if got := queueName("https://sqs.us-east-1.amazonaws.com/123/solidarytech-donation-events"); got != "solidarytech-donation-events" {
		t.Fatalf("nome da fila inesperado: %s", got)
	}
}
