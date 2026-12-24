import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mapache_mobile/data/gateway.dart';
import 'package:mapache_mobile/data/secure_store.dart';
import 'package:mapache_mobile/data/session.dart';

class FakeGateway extends Gateway {
  FakeGateway() : super(Uri.parse('http://gateway.test'));

  final calls = <(String, Object?)>[];
  final refreshes = <Completer<Response<dynamic>>>[];

  @override
  Future<Response<dynamic>> send(String method, String path, {Object? body, String? token}) {
    calls.add((path, body));
    if (path == '/api/auth/refresh') {
      final c = Completer<Response<dynamic>>();
      refreshes.add(c);
      return c.future;
    }
    return Future.value(respond(204, null));
  }

  static Response<dynamic> respond(int status, Object? data) =>
      Response(requestOptions: RequestOptions(), statusCode: status, data: data == null ? null : {'data': data});

  static Map<String, Object> tokens(String access, String refresh, DateTime now) => {
    'access_token': access,
    'token_type': 'Bearer',
    'expires_in': 900,
    'refresh_token': refresh,
    'refresh_expires_at': now.add(const Duration(days: 7)).toUtc().toIso8601String(),
    'session_id': 'ses_1',
  };
}

void main() {
  late DateTime now;
  late FakeGateway gateway;
  late MemoryStore store;
  late SessionManager session;

  setUp(() async {
    now = DateTime.utc(2026, 12, 24, 12);
    gateway = FakeGateway();
    store = MemoryStore();
    session = SessionManager(gateway: gateway, store: store, clock: () => now);
    await store.write(
      SessionManager.storageKey,
      '{"access_token":"at1","access_expires_at":"${now.add(const Duration(minutes: 15)).toIso8601String()}",'
      '"refresh_token":"rt1","refresh_expires_at":"${now.add(const Duration(days: 7)).toIso8601String()}"}',
    );
    await session.load();
  });

  test('a fresh access token is returned without refreshing', () async {
    expect(await session.accessToken(), 'at1');
    expect(gateway.refreshes, isEmpty);
  });

  test('concurrent callers share one refresh of an expiring token', () async {
    now = now.add(const Duration(minutes: 15));
    final waits = [session.accessToken(), session.accessToken(), session.accessToken()];
    await Future<void>.delayed(Duration.zero);
    expect(gateway.refreshes, hasLength(1));
    gateway.refreshes.single.complete(FakeGateway.respond(200, FakeGateway.tokens('at2', 'rt2', now)));
    expect(await Future.wait(waits), ['at2', 'at2', 'at2']);
    expect(gateway.calls.where((c) => c.$1 == '/api/auth/refresh').single.$2, {'refresh_token': 'rt1'});
    expect(await store.read(SessionManager.storageKey), contains('rt2'));
  });

  test('callers rejected with the same token refresh once and the old refresh token is never reused', () async {
    final first = session.accessToken(rejected: 'at1');
    final second = session.accessToken(rejected: 'at1');
    await Future<void>.delayed(Duration.zero);
    gateway.refreshes.single.complete(FakeGateway.respond(200, FakeGateway.tokens('at2', 'rt2', now)));
    expect(await first, 'at2');
    expect(await second, 'at2');

    final late = await session.accessToken(rejected: 'at1');
    expect(late, 'at2');
    expect(gateway.refreshes, hasLength(1));
  });

  test('a refused refresh ends the session', () async {
    final signedIn = <bool>[];
    session.changes.listen(signedIn.add);
    final wait = session.accessToken(rejected: 'at1');
    await Future<void>.delayed(Duration.zero);
    gateway.refreshes.single.complete(FakeGateway.respond(401, {'message': 'session revoked'}));
    await expectLater(wait, throwsA(isA<SessionExpiredException>()));
    expect(session.signedIn, isFalse);
    expect(await store.read(SessionManager.storageKey), isNull);
    await Future<void>.delayed(Duration.zero);
    expect(signedIn, [false]);
  });

  test('signing out sends the refresh token and clears storage', () async {
    await session.signOut();
    expect(gateway.calls.single.$1, '/api/auth/logout');
    expect(gateway.calls.single.$2, {'refresh_token': 'rt1'});
    expect(session.signedIn, isFalse);
    expect(await store.read(SessionManager.storageKey), isNull);
  });
}
