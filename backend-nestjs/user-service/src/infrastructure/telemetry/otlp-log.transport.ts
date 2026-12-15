import * as winston from 'winston';
import { trace, context } from '@opentelemetry/api';

interface OtlpLogInfo {
  trace_id?: unknown;
  span_id?: unknown;
  level?: unknown;
  message?: unknown;
  context?: unknown;
}

export class OtlpLogTransport extends winston.transports.Console {
  private otelEndpoint: string;
  private serviceName: string;
  private serviceVersion: string;
  private podName: string;
  private podNamespace: string;
  private nodeName: string;
  private clusterName: string;

  constructor(opts?: { serviceName?: string }) {
    super();
    this.otelEndpoint =
      process.env.OTEL_EXPORTER_OTLP_ENDPOINT ||
      'http://otel-collector.fintech.svc.cluster.local:4318';
    this.serviceName =
      opts?.serviceName || process.env.OTEL_SERVICE_NAME || 'user-service';
    this.serviceVersion =
      process.env.OTEL_SERVICE_VERSION ||
      process.env.APP_VERSION ||
      process.env.npm_package_version ||
      '1.0.0';
    this.podName =
      process.env.POD_NAME || process.env.HOSTNAME || 'unknown-pod';
    this.podNamespace = process.env.POD_NAMESPACE || 'fintech';
    this.nodeName = process.env.NODE_NAME || 'k8s-node';
    this.clusterName = process.env.CLUSTER_NAME || 'fintech-k8s-cluster';
  }

  log(info: OtlpLogInfo, callback: () => void) {
    try {
      const currentSpan = trace.getSpan(context.active());
      const traceId =
        currentSpan?.spanContext().traceId ||
        (typeof info.trace_id === 'string' ? info.trace_id : '');
      const spanId =
        currentSpan?.spanContext().spanId ||
        (typeof info.span_id === 'string' ? info.span_id : '');

      const levelStr =
        typeof info.level === 'string' ? info.level.toLowerCase() : 'info';
      let severityNumber = 9; // INFO
      if (levelStr.includes('error')) severityNumber = 17;
      else if (levelStr.includes('warn')) severityNumber = 13;
      else if (levelStr.includes('debug')) severityNumber = 5;

      const logBody =
        typeof info.message === 'string'
          ? info.message
          : JSON.stringify(info.message);

      const contextAttr =
        typeof info.context === 'string' ? info.context : this.serviceName;

      const payload = {
        resourceLogs: [
          {
            resource: {
              attributes: [
                {
                  key: 'service.name',
                  value: { stringValue: this.serviceName },
                },
                {
                  key: 'service.version',
                  value: { stringValue: this.serviceVersion },
                },
                { key: 'k8s.pod.name', value: { stringValue: this.podName } },
                {
                  key: 'k8s.namespace.name',
                  value: { stringValue: this.podNamespace },
                },
                { key: 'k8s.node.name', value: { stringValue: this.nodeName } },
                {
                  key: 'k8s.deployment.name',
                  value: { stringValue: this.serviceName },
                },
                {
                  key: 'k8s.container.name',
                  value: { stringValue: this.serviceName },
                },
                {
                  key: 'k8s.cluster.name',
                  value: { stringValue: this.clusterName },
                },
                { key: 'host.name', value: { stringValue: this.podName } },
                {
                  key: 'deployment.environment',
                  value: { stringValue: process.env.NODE_ENV || 'production' },
                },
              ],
            },
            scopeLogs: [
              {
                scope: { name: this.serviceName },
                logRecords: [
                  {
                    timeUnixNano: String(BigInt(Date.now()) * 1000000n),
                    severityNumber: severityNumber,
                    severityText: levelStr.toUpperCase(),
                    body: { stringValue: logBody },
                    traceId: traceId,
                    spanId: spanId,
                    attributes: [
                      {
                        key: 'context',
                        value: {
                          stringValue: contextAttr,
                        },
                      },
                    ],
                  },
                ],
              },
            ],
          },
        ],
      };

      fetch(`${this.otelEndpoint.replace(/\/$/, '')}/v1/logs`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      }).catch(() => {});
    } catch {
      // Ignorar errores
    }

    if (callback) callback();
  }
}
