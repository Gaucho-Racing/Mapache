import 'package:dio/dio.dart';

import 'reachability.dart';

class ApiException implements Exception {
  ApiException(this.status, this.message, {this.retryAfterSeconds, this.data});

  final int status;
  final String message;
  final int? retryAfterSeconds;
  final Map<String, dynamic>? data;

  @override
  String toString() => message;
}

class SessionExpiredException implements Exception {
  @override
  String toString() => 'Your session has ended. Sign in again.';
}

class NetworkException implements Exception {
  NetworkException(this.cause);

  final Object cause;

  @override
  String toString() => 'Could not reach Mapache. Check your connection.';
}

/// Sends JSON to kerbecs and unwraps its `{"data": ...}` envelope.
class Gateway {
  Gateway(Uri baseUrl, {Dio? dio, this.reachability})
    : _dio =
          dio ??
          Dio(
            BaseOptions(
              baseUrl: baseUrl.toString(),
              connectTimeout: const Duration(seconds: 10),
              receiveTimeout: const Duration(seconds: 20),
              validateStatus: (_) => true,
              responseType: ResponseType.json,
            ),
          );

  final Dio _dio;
  final Reachability? reachability;

  Future<Response<dynamic>> send(String method, String path, {Object? body, String? token}) async {
    try {
      final response = await _dio.request<dynamic>(
        path,
        data: body,
        options: Options(
          method: method,
          contentType: body == null ? null : Headers.jsonContentType,
          headers: {if (token != null) 'Authorization': 'Bearer $token'},
        ),
      );
      reachability?.report(true);
      return response;
    } on DioException catch (e) {
      if (unreachable(e)) reachability?.report(false);
      throw NetworkException(e);
    }
  }

  /// Errors that mean nothing answered, as opposed to a slow or broken reply.
  static bool unreachable(DioException e) => switch (e.type) {
    DioExceptionType.connectionError || DioExceptionType.connectionTimeout || DioExceptionType.unknown => true,
    _ => false,
  };

  static dynamic unwrap(Response<dynamic> response) {
    final body = response.data;
    final data = body is Map<String, dynamic> ? body['data'] : null;
    final status = response.statusCode ?? 0;
    if (status >= 200 && status < 300) return data;
    final details = data is Map<String, dynamic> ? data : null;
    final message = details?['message'];
    final retryAfter = details?['retry_after_seconds'];
    throw ApiException(
      status,
      message is String && message.isNotEmpty ? _capitalize(message) : 'Request failed ($status)',
      retryAfterSeconds: retryAfter is num ? retryAfter.toInt() : null,
      data: details,
    );
  }

  static String _capitalize(String s) => s[0].toUpperCase() + s.substring(1);
}

String errorMessage(Object error) => switch (error) {
  ApiException() || SessionExpiredException() || NetworkException() => error.toString(),
  _ => 'Something went wrong. Try again.',
};
