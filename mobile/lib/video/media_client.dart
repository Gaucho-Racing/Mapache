import 'dart:io';

import 'package:dio/dio.dart';

import '../data/gateway.dart';

class PresignedUpload {
  const PresignedUpload({required this.url, required this.method, required this.headers});

  factory PresignedUpload.fromJson(Map<String, dynamic> json) => PresignedUpload(
    url: json['url'] as String,
    method: json['method'] as String,
    headers: (json['headers'] as Map<String, dynamic>).cast<String, String>(),
  );

  final String url;
  final String method;
  final Map<String, String> headers;
}

class LiveToken {
  const LiveToken({required this.url, required this.token});

  factory LiveToken.fromJson(Map<String, dynamic> json) =>
      LiveToken(url: json['url'] as String, token: json['token'] as String);

  final String url;
  final String token;
}

class StorageRejected implements Exception {
  StorageRejected(this.status);

  final int status;

  @override
  String toString() => 'Storage refused the upload ($status)';
}

/// The media service's device routes, authenticated with the vehicle
/// connection's upload key, plus the presigned uploads they hand out.
class MediaClient {
  MediaClient(this._gateway, {Dio? storage})
    : _storage =
          storage ??
          Dio(
            BaseOptions(
              connectTimeout: const Duration(seconds: 15),
              sendTimeout: const Duration(minutes: 5),
              receiveTimeout: const Duration(seconds: 30),
              validateStatus: (_) => true,
            ),
          );

  final Gateway _gateway;
  final Dio _storage;

  String _video(String id) => '/api/media/videos/${Uri.encodeComponent(id)}';

  Future<dynamic> _send(String apiKey, String method, String path, {Object? body}) async =>
      Gateway.unwrap(await _gateway.send(method, path, body: body ?? const {}, token: apiKey));

  Future<String> createVideo(
    String apiKey, {
    required int startedAtUs,
    required String codec,
    required int width,
    required int height,
  }) async {
    final data = await _send(
      apiKey,
      'POST',
      '/api/media/videos',
      body: {'started_at_us': startedAtUs, 'codec': codec, 'width': width, 'height': height},
    );
    return (data as Map<String, dynamic>)['id'] as String;
  }

  Future<PresignedUpload> requestInit(String apiKey, String videoId, {required int sizeBytes}) async =>
      PresignedUpload.fromJson(
        await _send(apiKey, 'PUT', '${_video(videoId)}/init', body: {'size_bytes': sizeBytes}) as Map<String, dynamic>,
      );

  Future<void> completeInit(String apiKey, String videoId) => _send(apiKey, 'POST', '${_video(videoId)}/init/complete');

  Future<PresignedUpload> requestSegment(
    String apiKey,
    String videoId,
    int seq, {
    required int startedAtUs,
    required int durationUs,
    required int sizeBytes,
  }) async => PresignedUpload.fromJson(
    await _send(
      apiKey,
      'PUT',
      '${_video(videoId)}/segments/$seq',
      body: {'started_at_us': startedAtUs, 'duration_us': durationUs, 'size_bytes': sizeBytes},
    ) as Map<String, dynamic>,
  );

  Future<void> completeSegment(String apiKey, String videoId, int seq) =>
      _send(apiKey, 'POST', '${_video(videoId)}/segments/$seq/complete');

  Future<void> finish(String apiKey, String videoId, {required int endedAtUs}) =>
      _send(apiKey, 'POST', '${_video(videoId)}/finish', body: {'ended_at_us': endedAtUs});

  Future<LiveToken> publishLive(String apiKey) async =>
      LiveToken.fromJson(await _send(apiKey, 'POST', '/api/media/live/publish') as Map<String, dynamic>);

  /// Streams the file to storage with exactly the headers that were signed.
  /// [onProgress] gets the bytes sent so far; the signed headers carry the
  /// Content-Length that progress needs.
  Future<void> put(PresignedUpload upload, File file, {void Function(int sent)? onProgress}) async {
    final Response<dynamic> response;
    try {
      response = await _storage.requestUri<dynamic>(
        Uri.parse(upload.url),
        data: file.openRead(),
        options: Options(method: upload.method, headers: upload.headers, responseType: ResponseType.plain),
        onSendProgress: onProgress == null ? null : (sent, _) => onProgress(sent),
      );
    } on DioException catch (e) {
      throw NetworkException(e);
    }
    final status = response.statusCode ?? 0;
    if (status < 200 || status >= 300) throw StorageRejected(status);
  }
}
