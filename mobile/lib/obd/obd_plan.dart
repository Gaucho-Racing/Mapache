import 'dart:math';
import 'dart:typed_data';

import '../telemetry/signal.dart';

/// What to ask a vehicle's computers, worked out by Mapache from the CAN
/// Databases on its buses.
class ObdPlan {
  const ObdPlan({required this.databases, required this.requests});

  factory ObdPlan.fromJson(Map<String, dynamic> json) => ObdPlan(
    databases: [for (final d in json['databases'] as List) ObdDatabase.fromJson(d as Map<String, dynamic>)],
    requests: [for (final r in json['requests'] as List) ObdRequest.fromJson(r as Map<String, dynamic>)],
  );

  final List<ObdDatabase> databases;
  final List<ObdRequest> requests;
}

class ObdDatabase {
  const ObdDatabase({required this.name, required this.version, required this.requestCount});

  factory ObdDatabase.fromJson(Map<String, dynamic> json) => ObdDatabase(
    name: json['name'] as String,
    version: json['version'] as int,
    requestCount: json['request_count'] as int,
  );

  final String name;
  final int version;
  final int requestCount;
}

/// One diagnostic read, and the CAN message its answer decodes as.
class ObdRequest {
  const ObdRequest({
    required this.bus,
    required this.messageId,
    required this.extended,
    required this.txId,
    this.txAddress,
    this.rxAddress,
    required this.data,
    required this.periodMs,
    required this.lengthPrefixed,
    required this.signals,
  });

  factory ObdRequest.fromJson(Map<String, dynamic> json) => ObdRequest(
    bus: json['bus'] as int,
    messageId: json['message_id'] as int,
    extended: json['extended'] as bool,
    txId: json['tx_id'] as int,
    txAddress: json['tx_address'] as int?,
    rxAddress: json['rx_address'] as int?,
    data: json['data'] as String,
    periodMs: json['period_ms'] as int,
    lengthPrefixed: json['length_prefixed'] as bool,
    signals: [for (final s in json['signals'] as List) ObdSignal.fromJson(s as Map<String, dynamic>)],
  );

  final int bus;
  final int messageId;
  final bool extended;
  final int txId;

  /// The byte that starts every frame to and from an ECU behind a gateway.
  final int? txAddress;
  final int? rxAddress;

  /// The request in hex, service first.
  final String data;

  /// The pause between two requests, 0 to ask as often as possible.
  final int periodMs;
  final bool lengthPrefixed;
  final List<ObdSignal> signals;

  List<Signal> decode(List<int> answer, int ts) {
    final payload = lengthPrefixed ? [answer.length & 0xFF, ...answer] : answer;
    return [
      for (final s in signals)
        if (s.decode(payload) case final value?) Signal(s.name, ts, value),
    ];
  }
}

/// Decodes on the phone only to show values live; Mapache decodes the
/// uploaded answers itself.
class ObdSignal {
  ObdSignal({
    required this.name,
    required this.label,
    required this.unit,
    required int startBit,
    required int size,
    required bool bigEndian,
    required this.signed,
    required this.valueType,
    required this.factor,
    required this.offset,
  }) : _bits = _bitPositions(startBit, size, bigEndian);

  factory ObdSignal.fromJson(Map<String, dynamic> json) => ObdSignal(
    name: json['name'] as String,
    label: json['label'] as String,
    unit: json['unit'] as String,
    startBit: json['start_bit'] as int,
    size: json['size'] as int,
    bigEndian: json['byte_order'] == 'big_endian',
    signed: json['signed'] as bool,
    valueType: json['value_type'] as String,
    factor: (json['factor'] as num).toDouble(),
    offset: (json['offset'] as num).toDouble(),
  );

  final String name;
  final String label;
  final String unit;
  final bool signed;
  final String valueType;
  final double factor;
  final double offset;

  /// Where each bit of the raw value sits, least significant first.
  final List<int> _bits;

  static List<int> _bitPositions(int start, int size, bool bigEndian) {
    if (!bigEndian) return [for (var i = 0; i < size; i++) start + i];
    final bits = List.filled(size, 0);
    var at = start;
    for (var i = size - 1; i >= 0; i--) {
      bits[i] = at;
      at += at % 8 == 0 ? 15 : -1;
    }
    return bits;
  }

  double? decode(List<int> payload) {
    var raw = 0;
    for (final (i, at) in _bits.indexed) {
      if (at ~/ 8 >= payload.length) return null;
      if (payload[at ~/ 8] >> (at % 8) & 1 == 1) raw |= 1 << i;
    }
    final value = _number(raw) * factor + offset;
    return value.isFinite ? value : null;
  }

  double _number(int raw) {
    final size = _bits.length;
    final bytes = ByteData(8)..setInt64(0, raw);
    return switch (valueType) {
      'double' => bytes.getFloat64(0),
      'float' => size == 16 ? _half(raw) : bytes.getFloat32(4),
      _ when signed => raw.toSigned(size).toDouble(),
      _ => BigInt.from(raw).toUnsigned(64).toDouble(),
    };
  }

  static double _half(int raw) {
    final sign = raw & 0x8000 == 0 ? 1.0 : -1.0;
    final exponent = raw >> 10 & 0x1F;
    final fraction = raw & 0x3FF;
    if (exponent == 0x1F) return fraction == 0 ? sign * double.infinity : double.nan;
    if (exponent == 0) return sign * fraction * pow(2, -24);
    return sign * (1 + fraction / 1024) * pow(2, exponent - 15);
  }
}
