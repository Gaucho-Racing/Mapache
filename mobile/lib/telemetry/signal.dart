import 'package:geolocator/geolocator.dart';

/// One reading in Mapache's signal contract: a lowercase dotted name, the
/// device clock in Unix microseconds and a finite value.
class Signal {
  const Signal(this.name, this.ts, this.value);

  final String name;
  final int ts;
  final double value;

  Map<String, Object> toJson() => {'name': name, 'ts': ts, 'value': value};
}

abstract final class GpsSignals {
  static const latitude = 'phone.gps.latitude';
  static const longitude = 'phone.gps.longitude';
  static const speed = 'phone.gps.speed';
  static const accuracy = 'phone.gps.accuracy';

  /// An unknown speed or accuracy arrives as a placeholder (0 on Android,
  /// negative on iOS), so it is left out rather than sent as a reading.
  static List<Signal> fromPosition(Position p) {
    final ts = p.timestamp.toUtc().microsecondsSinceEpoch;
    return [
      if (p.latitude.isFinite) Signal(latitude, ts, p.latitude),
      if (p.longitude.isFinite) Signal(longitude, ts, p.longitude),
      if (p.hasSpeed && p.speed.isFinite && p.speed >= 0) Signal(speed, ts, p.speed),
      if (p.hasAccuracy && p.accuracy.isFinite && p.accuracy >= 0) Signal(accuracy, ts, p.accuracy),
    ];
  }
}
