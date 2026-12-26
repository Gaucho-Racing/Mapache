import 'package:dio/dio.dart';

import 'signal.dart';

/// Outdoor conditions where the phone is, since phones have no outdoor
/// thermometer. They come from Open-Meteo's forecast models (free, no key),
/// so they describe the area around the track, not the car. Units: °C,
/// percent, millimetres over the last model step, m/s and degrees the wind
/// blows from.
abstract final class WeatherSignals {
  static const temperature = 'weather.temperature';
  static const apparentTemperature = 'weather.apparent_temperature';
  static const humidity = 'weather.humidity';
  static const precipitation = 'weather.precipitation';
  static const cloudCover = 'weather.cloud_cover';
  static const windSpeed = 'weather.wind_speed';
  static const windDirection = 'weather.wind_direction';
  static const windGusts = 'weather.wind_gusts';
}

class WeatherSource {
  WeatherSource({Dio? dio})
    : _dio =
          dio ??
          Dio(
            BaseOptions(
              baseUrl: 'https://api.open-meteo.com',
              connectTimeout: const Duration(seconds: 10),
              receiveTimeout: const Duration(seconds: 10),
            ),
          );

  static const _fields = {
    'temperature_2m': WeatherSignals.temperature,
    'apparent_temperature': WeatherSignals.apparentTemperature,
    'relative_humidity_2m': WeatherSignals.humidity,
    'precipitation': WeatherSignals.precipitation,
    'cloud_cover': WeatherSignals.cloudCover,
    'wind_speed_10m': WeatherSignals.windSpeed,
    'wind_direction_10m': WeatherSignals.windDirection,
    'wind_gusts_10m': WeatherSignals.windGusts,
  };

  final Dio _dio;

  /// Conditions now, stamped with the phone's clock. The position is rounded
  /// to about a kilometre, finer than the models resolve.
  Future<List<Signal>> current(double latitude, double longitude) async {
    final response = await _dio.get<Map<String, dynamic>>(
      '/v1/forecast',
      queryParameters: {
        'latitude': latitude.toStringAsFixed(2),
        'longitude': longitude.toStringAsFixed(2),
        'current': _fields.keys.join(','),
        'wind_speed_unit': 'ms',
      },
    );
    final current = response.data?['current'];
    if (current is! Map) throw const FormatException('Open-Meteo returned no current conditions');
    final ts = DateTime.now().toUtc().microsecondsSinceEpoch;
    return [
      for (final MapEntry(key: field, value: name) in _fields.entries)
        if (current[field] case final num value when value.isFinite) Signal(name, ts, value.toDouble()),
    ];
  }
}
