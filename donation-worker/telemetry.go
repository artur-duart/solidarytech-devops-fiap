package main

import (
	"context"
	"os"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

const instrumentationName = "donation-worker"

type workerMetrics struct {
	receiptsIssued     metric.Int64Counter
	processingFailures metric.Int64Counter
	receiptLag         metric.Float64Histogram
}

func newWorkerMetrics() (*workerMetrics, error) {
	meter := otel.Meter(instrumentationName)

	issued, err := meter.Int64Counter("donation.receipts.issued",
		metric.WithDescription("Recibos de doação emitidos."),
		metric.WithUnit("{receipt}"))
	if err != nil {
		return nil, err
	}

	failures, err := meter.Int64Counter("donation.events.processing.failures",
		metric.WithDescription("Eventos de doação que não puderam ser processados."),
		metric.WithUnit("{event}"))
	if err != nil {
		return nil, err
	}

	lag, err := meter.Float64Histogram("donation.receipt.lag",
		metric.WithDescription("Tempo entre o registro da doação e a emissão do recibo."),
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(0.5, 1, 2, 5, 10, 30, 60, 120, 300))
	if err != nil {
		return nil, err
	}

	return &workerMetrics{receiptsIssued: issued, processingFailures: failures, receiptLag: lag}, nil
}

func telemetryEnabled() bool {
	return os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != ""
}

func initTelemetry(ctx context.Context) (func(context.Context) error, error) {
	traceExporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, err
	}

	metricExporter, err := otlpmetrichttp.New(ctx)
	if err != nil {
		return nil, err
	}

	res, err := resource.New(ctx,
		resource.WithFromEnv(),
		resource.WithTelemetrySDK(),
		resource.WithHost(),
	)
	if err != nil {
		return nil, err
	}

	tracerProvider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(traceExporter),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tracerProvider)

	meterProvider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter)),
		sdkmetric.WithResource(res),
	)
	otel.SetMeterProvider(meterProvider)

	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	return func(shutdownCtx context.Context) error {
		traceErr := tracerProvider.Shutdown(shutdownCtx)
		metricErr := meterProvider.Shutdown(shutdownCtx)
		if traceErr != nil {
			return traceErr
		}
		return metricErr
	}, nil
}
