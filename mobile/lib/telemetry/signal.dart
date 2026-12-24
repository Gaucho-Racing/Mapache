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
  static const accuracy = 'phone.gps.accuracy';
  static const altitude = 'phone.gps.altitude';
  static const altitudeAccuracy = 'phone.gps.altitude_accuracy';
  static const speed = 'phone.gps.speed';
  static const speedAccuracy = 'phone.gps.speed_accuracy';
  static const verticalSpeed = 'phone.gps.vertical_speed';
  static const verticalSpeedAccuracy = 'phone.gps.vertical_speed_accuracy';
  static const course = 'phone.gps.course';
  static const courseAccuracy = 'phone.gps.course_accuracy';
  static const floor = 'phone.gps.floor';
  static const mocked = 'phone.gps.mocked';

  /// A value the platform did not measure arrives as a 0 placeholder with its
  /// `has*` flag false, so it is left out rather than sent as a reading.
  /// geolocator's `heading` is the course over ground, not a compass heading.
  static List<Signal> fromPosition(Position p) {
    final ts = p.timestamp.toUtc().microsecondsSinceEpoch;
    final signals = <Signal>[];
    void add(String name, double value, {bool measured = true, bool nonNegative = false}) {
      if (measured && value.isFinite && (!nonNegative || value >= 0)) signals.add(Signal(name, ts, value));
    }

    add(latitude, p.latitude);
    add(longitude, p.longitude);
    add(accuracy, p.accuracy, measured: p.hasAccuracy, nonNegative: true);
    add(altitude, p.altitude, measured: p.hasAltitude);
    add(altitudeAccuracy, p.altitudeAccuracy, measured: p.hasAltitudeAccuracy, nonNegative: true);
    add(speed, p.speed, measured: p.hasSpeed, nonNegative: true);
    add(speedAccuracy, p.speedAccuracy, measured: p.hasSpeedAccuracy, nonNegative: true);
    add(verticalSpeed, p.verticalSpeed, measured: p.hasVerticalSpeed);
    add(verticalSpeedAccuracy, p.verticalSpeedAccuracy, measured: p.hasVerticalSpeedAccuracy, nonNegative: true);
    add(course, p.heading, measured: p.hasHeading, nonNegative: true);
    add(courseAccuracy, p.headingAccuracy, measured: p.hasHeadingAccuracy, nonNegative: true);
    if (p.floor case final floor?) add(GpsSignals.floor, floor.toDouble());
    add(mocked, p.isMocked ? 1 : 0);
    return signals;
  }
}
