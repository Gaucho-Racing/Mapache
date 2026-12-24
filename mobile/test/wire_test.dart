import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:geolocator/geolocator.dart';
import 'package:mapache_mobile/config.dart';
import 'package:mapache_mobile/data/gateway.dart';
import 'package:mapache_mobile/data/key_store.dart';
import 'package:mapache_mobile/telemetry/mqtt_uploader.dart';
import 'package:mapache_mobile/telemetry/signal.dart';
import 'package:mapache_mobile/ui/phone_panels.dart';

Position position({double speed = 3.5, bool hasSpeed = true, double accuracy = 4, bool hasAccuracy = true}) => Position(
  latitude: 34.414,
  longitude: -119.8489,
  timestamp: DateTime.utc(2026, 12, 24, 12, 0, 0, 0, 250),
  accuracy: accuracy,
  hasAccuracy: hasAccuracy,
  altitude: 0,
  altitudeAccuracy: 0,
  heading: 0,
  headingAccuracy: 0,
  speed: speed,
  hasSpeed: hasSpeed,
  speedAccuracy: 0,
);

void main() {
  test('a GPS fix becomes named signals stamped in microseconds', () {
    final signals = GpsSignals.fromPosition(position());
    expect(signals.map((s) => s.name), [
      'phone.gps.latitude',
      'phone.gps.longitude',
      'phone.gps.accuracy',
      'phone.gps.speed',
      'phone.gps.mocked',
    ]);
    expect(signals.map((s) => s.ts).toSet(), {DateTime.utc(2026, 12, 24, 12).microsecondsSinceEpoch + 250});
    expect(signals.first.toJson(), {'name': 'phone.gps.latitude', 'ts': signals.first.ts, 'value': 34.414});
  });

  test('every measured value is sent, with course from heading', () {
    final full = Position(
      latitude: 34.414,
      longitude: -119.8489,
      timestamp: DateTime.utc(2026, 12, 24),
      accuracy: 4,
      hasAccuracy: true,
      altitude: 12.5,
      hasAltitude: true,
      altitudeAccuracy: 3,
      hasAltitudeAccuracy: true,
      heading: 271,
      hasHeading: true,
      headingAccuracy: 5,
      hasHeadingAccuracy: true,
      speed: 20,
      hasSpeed: true,
      speedAccuracy: 0.4,
      hasSpeedAccuracy: true,
      floor: 2,
      isMocked: true,
    );
    expect(
      {for (final s in GpsSignals.fromPosition(full)) s.name: s.value},
      {
        'phone.gps.latitude': 34.414,
        'phone.gps.longitude': -119.8489,
        'phone.gps.accuracy': 4,
        'phone.gps.altitude': 12.5,
        'phone.gps.altitude_accuracy': 3,
        'phone.gps.speed': 20,
        'phone.gps.speed_accuracy': 0.4,
        'phone.gps.course': 271,
        'phone.gps.course_accuracy': 5,
        'phone.gps.floor': 2,
        'phone.gps.mocked': 1,
      },
    );
  });

  test('unknown speed and accuracy are left out', () {
    List<String> names(List<Signal> signals) => signals.map((s) => s.name).toList();
    expect(names(GpsSignals.fromPosition(position(speed: 0, hasSpeed: false))), isNot(contains('phone.gps.speed')));
    expect(names(GpsSignals.fromPosition(position(speed: -1))), isNot(contains('phone.gps.speed')));
    expect(names(GpsSignals.fromPosition(position(accuracy: -1))), isNot(contains('phone.gps.accuracy')));
  });

  test('the key id is the part of the key before the dot', () {
    expect(keyIdOf('mpk_01JABC.s3cret'), 'mpk_01JABC');
    expect(() => keyIdOf('mprt_01JABC.s3cret'), throwsFormatException);
    expect(() => keyIdOf('mpk_01JABC'), throwsFormatException);
  });

  test('errors carry the envelope message and retry hint', () {
    final response = Response<dynamic>(
      requestOptions: RequestOptions(),
      statusCode: 429,
      data: {
        'data': {'message': 'too many requests', 'retry_after_seconds': 7},
      },
    );
    expect(
      () => Gateway.unwrap(response),
      throwsA(
        isA<ApiException>()
            .having((e) => e.status, 'status', 429)
            .having((e) => e.message, 'message', 'Too many requests')
            .having((e) => e.retryAfterSeconds, 'retry', 7),
      ),
    );
  });

  test('ingest reports parse rejections and rate limits', () {
    final at = DateTime(2026);
    final rejected = IngestReport.parse(
      '{"accepted":1,"rejected":1,"errors":[{"index":0,"error":"value must be finite"}]}',
      at,
    );
    expect(rejected.message, '1 reading(s) rejected');
    expect(rejected.rowErrors, ['#0: value must be finite']);
    expect(rejected.retryAfter, isNull);

    final limited = IngestReport.parse(
      '{"message":"rate limited","retry_after_ms":1500,"accepted":0,"rejected":4,"errors":[]}',
      at,
    );
    expect(limited.retryAfter, const Duration(milliseconds: 1500));
  });

  test('MQTT URLs pick TLS and default ports', () {
    final staging = AppConfig(
      environment: 'staging',
      apiBaseUrl: Uri.parse('https://mapache-staging.racing'),
      mqttUri: Uri.parse('mqtts://mqtt.mapache-staging.racing:8883'),
    );
    expect((staging.mqttSecure, staging.mqttHost, staging.mqttPort), (true, 'mqtt.mapache-staging.racing', 8883));
    final local = AppConfig(
      environment: 'local',
      apiBaseUrl: Uri.parse('http://10.0.0.5:10310'),
      mqttUri: Uri.parse('mqtt://10.0.0.5'),
    );
    expect((local.mqttSecure, local.mqttPort), (false, 1883));
    expect(
      () => AppConfig(environment: 'x', apiBaseUrl: Uri.parse('http://h'), mqttUri: Uri.parse('ws://h')),
      throwsArgumentError,
    );
  });

  test('the default device name leads with the first name', () {
    expect(defaultDeviceName('Bharat', 'iPhone 17 Pro'), "Bharat's iPhone 17 Pro");
    expect(defaultDeviceName('  ', 'Pixel 9'), 'Pixel 9');
    expect(defaultDeviceName(null, 'Pixel 9'), 'Pixel 9');
    expect(defaultDeviceName('x' * 95, 'Pixel 9'), 'Pixel 9');
  });
}
