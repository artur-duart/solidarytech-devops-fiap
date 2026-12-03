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

const instrumentationName = "donation-service"

type businessMetrics struct {
	donationsCreated     metric.Int64Counter
	donationAmount       metric.Float64Histogram
	eventPublishFailures metric.Int64Counter
}

func newBusinessMetrics() (*businessMetrics, error) {
	meter := otel.Meter(instrumentationName)

	created, err := meter.Int64Counter("donations.created",
		metric.WithDescription("Doações registradas com sucesso."),
		metric.WithUnit("{donation}"))
	if err != nil {
		return nil, err
	}

	amount, err := meter.Float64Histogram("donation.amount",
		metric.WithDescription("Valor de cada doação registrada."),
		metric.WithUnit("{BRL}"),
		metric.WithExplicitBucketBoundaries(10, 25, 50, 100, 250, 500, 1000, 5000))
	if err != nil {
		return nil, err
	}

	failures, err := meter.Int64Counter("donation.events.publish.failures",
		metric.WithDescription("Eventos de doação que não chegaram à fila."),
		metric.WithUnit("{event}"))
	if err != nil {
		return nil, err
	}

	return &businessMetrics{donationsCreated: created, donationAmount: amount, eventPublishFailures: failures}, nil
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
