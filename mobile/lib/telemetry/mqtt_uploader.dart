import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:mqtt5_client/mqtt5_client.dart';
import 'package:mqtt5_client/mqtt5_server_client.dart';
import 'package:typed_data/typed_data.dart';

import '../config.dart';
import '../data/key_store.dart';
import '../data/reachability.dart';
import 'upload_queue.dart';

enum LinkState { connecting, connected, reconnecting, refused, stopped }

/// A report from ingest on the key's errors topic.
class IngestReport {
  IngestReport({
    required this.at,
    required this.message,
    this.rejected = 0,
    this.rowErrors = const [],
    this.retryAfter,
    this.kind,
  });

  factory IngestReport.parse(String payload, DateTime at) {
    final json = jsonDecode(payload) as Map<String, dynamic>;
    final errors = ((json['errors'] as List?) ?? const [])
        .cast<Map<String, dynamic>>()
        .map((e) => '#${e['index']}: ${e['error']}')
        .toList();
    final retryMs = (json['retry_after_ms'] as num?)?.toInt() ?? 0;
    final rejected = (json['rejected'] as num?)?.toInt() ?? 0;
    final message = json['message'] as String?;
    return IngestReport(
      at: at,
      message: message ?? (rejected > 0 ? '$rejected reading(s) rejected' : 'Ingest reported a problem'),
      rejected: rejected,
      rowErrors: errors,
      retryAfter: retryMs > 0 ? Duration(milliseconds: retryMs) : null,
      kind: json['kind'] as String?,
    );
  }

  final DateTime at;
  final String message;
  final int rejected;
  final List<String> rowErrors;
  final Duration? retryAfter;
  final String? kind;

  /// The key was revoked, replaced or disconnected, or its device disabled or
  /// vehicle archived, after this connection was made.
  bool get refusesKey => kind == 'credential';
}

/// Publishes queued readings for one upload key, one batch per tick, and
/// reconnects with backoff when the broker goes away.
class MqttUploader {
  MqttUploader({
    required this.config,
    required this.apiKey,
    required this.queue,
    required this.onChange,
    required this.onReport,
    this.reachability,
    this.tick = const Duration(seconds: 1),
    this.maxInFlight = 8,
  }) : keyId = keyIdOf(apiKey);

  final AppConfig config;
  final String apiKey;
  final String keyId;
  final UploadQueue queue;
  final void Function() onChange;
  final void Function(IngestReport report) onReport;
  final Reachability? reachability;
  final Duration tick;
  final int maxInFlight;

  MqttServerClient? _client;
  final _subscriptions = <StreamSubscription<Object?>>[];
  final _seqByMessageId = <int, int>{};
  Timer? _ticker;
  Timer? _reconnect;
  int _attempt = 0;
  bool _stopping = false;
  bool _connecting = false;

  LinkState state = LinkState.connecting;
  String? lastError;

  String get _errorsTopic => 'ingest/$keyId/errors';

  void start() {
    _stopping = false;
    _ticker = Timer.periodic(tick, (_) => flush());
    unawaited(_connect());
  }

  /// Skips the rest of the backoff, for when the network comes back.
  void reconnectNow() {
    if (_stopping || _connecting || state == LinkState.connected || state == LinkState.refused) return;
    _reconnect?.cancel();
    unawaited(_connect());
  }

  /// Gives queued readings up to [grace] to reach the broker, then disconnects.
  Future<void> stop({Duration grace = const Duration(seconds: 3)}) async {
    _ticker?.cancel();
    final deadline = DateTime.now().add(grace);
    while (state == LinkState.connected && !queue.isEmpty && DateTime.now().isBefore(deadline)) {
      flush();
      await Future<void>.delayed(const Duration(milliseconds: 100));
    }
    _stopping = true;
    _reconnect?.cancel();
    _teardown();
    _setState(LinkState.stopped);
  }

  void flush() {
    final client = _client;
    if (client == null || state != LinkState.connected) return;
    while (queue.inFlightBatches < maxInFlight) {
      final batch = queue.take();
      if (batch == null) break;
      try {
        final kind = batch.frames ? 'frames' : 'signals';
        final json = jsonEncode({kind: batch.readings});
        final payload = MqttPayloadBuilder()..addUTF8String(json);
        batch.bytes = payload.payload!.length;
        final message = MqttPublishMessage()
            .toTopic('ingest/$keyId/$kind')
            .withQos(MqttQos.atLeastOnce)
            .withResponseCorrelationdata(Uint8Buffer()..addAll(utf8.encode('${batch.seq}')))
            .publishData(payload.payload!);
        _seqByMessageId[client.publishUserMessage(message)] = batch.seq;
      } on Exception catch (e) {
        queue.retry(batch.seq);
        lastError = 'Publish failed: $e';
        break;
      }
    }
    onChange();
  }

  Future<void> _connect() async {
    _setState(_attempt == 0 ? LinkState.connecting : LinkState.reconnecting);
    final client =
        MqttServerClient.withPort(config.mqttHost, '$keyId-mobile', config.mqttPort, maxConnectionAttempts: 1)
          ..secure = config.mqttSecure
          ..keepAlivePeriod = 30
          ..autoReconnect = false
          ..logging(on: false);
    client.connectionMessage = MqttConnectMessage().withClientIdentifier('$keyId-mobile').startClean();
    client.onDisconnected = () => _onDisconnected(client);
    _client = client;

    _connecting = true;
    try {
      await client.connect(keyId, apiKey);
    } on Exception catch (e) {
      lastError = '$e';
    } finally {
      _connecting = false;
    }
    if (_stopping || !identical(_client, client)) {
      client.disconnect();
      return;
    }
    final status = client.connectionStatus;
    if (status?.state != MqttConnectionState.connected) {
      final reason = status?.reasonCode;
      if (reason == MqttConnectReasonCode.badUsernameOrPassword ||
          reason == MqttConnectReasonCode.notAuthorized ||
          reason == MqttConnectReasonCode.clientIdentifierNotValid ||
          reason == MqttConnectReasonCode.banned) {
        lastError = 'The broker refused this upload key. Replace the key on the Record tab.';
        _teardown();
        _setState(LinkState.refused);
        return;
      }
      lastError ??= 'Could not reach the broker';
      _teardown();
      _scheduleReconnect();
      return;
    }

    _attempt = 0;
    lastError = null;
    _subscriptions
      ..add(
        client.published!.listen((m) {
          final seq = _seqByMessageId.remove(m.variableHeader!.messageIdentifier);
          if (seq != null) queue.acknowledge(seq);
          onChange();
        }),
      )
      ..add(
        client.publishFail!.listen((ack) {
          final seq = _seqByMessageId.remove(ack.variableHeader!.messageIdentifier);
          if (seq != null) queue.retry(seq);
          lastError = 'The broker refused a publish (${ack.variableHeader!.reasonCode})';
          onChange();
        }),
      )
      ..add(client.updates!.listen(_onUpdates));
    client.subscribe(_errorsTopic, MqttQos.atLeastOnce);
    _setState(LinkState.connected);
    reachability?.report(true);
    flush();
  }

  void _onUpdates(List<MqttReceivedMessage<MqttMessage>> messages) {
    for (final received in messages) {
      final message = received.payload;
      if (message is! MqttPublishMessage || received.topic != _errorsTopic) continue;
      final IngestReport report;
      try {
        report = IngestReport.parse(utf8.decode(message.payload.message!.toList()), DateTime.now());
      } on FormatException {
        continue;
      }
      final correlation = message.variableHeader?.correlationData;
      final seq = correlation == null ? null : int.tryParse(utf8.decode(correlation.toList()));
      if (report.refusesKey) {
        _refuseKey(seq);
        onReport(report);
        return;
      }
      if (report.retryAfter != null && seq != null) {
        Timer(report.retryAfter!, () {
          if (queue.retry(seq)) flush();
        });
      }
      onReport(report);
    }
  }

  /// The broker acked messages a revoked key sent before ingest dropped them,
  /// so the reported batch and everything sent after it go back in the queue
  /// before the connection closes. Reconnecting would only be refused.
  void _refuseKey(int? seq) {
    queue.retryInFlight();
    if (seq != null) queue.retryFrom(seq);
    lastError = 'Mapache refused this upload key. Replace the key on the Record tab.';
    _teardown();
    _setState(LinkState.refused);
  }

  void _onDisconnected(MqttServerClient client) {
    if (!identical(_client, client) || _stopping) return;
    _teardown();
    _scheduleReconnect();
  }

  void _scheduleReconnect() {
    queue.retryInFlight();
    final seconds = min(30, pow(2, min(_attempt, 5)).toInt());
    _attempt++;
    _setState(LinkState.reconnecting);
    _reconnect?.cancel();
    _reconnect = Timer(Duration(seconds: seconds), () {
      if (!_stopping) unawaited(_connect());
    });
  }

  void _teardown() {
    for (final s in _subscriptions) {
      unawaited(s.cancel());
    }
    _subscriptions.clear();
    _seqByMessageId.clear();
    final client = _client;
    _client = null;
    if (client != null) {
      client.onDisconnected = null;
      if (client.connectionStatus?.state == MqttConnectionState.connected) client.disconnect();
    }
  }

  void _setState(LinkState next) {
    state = next;
    onChange();
  }
}
