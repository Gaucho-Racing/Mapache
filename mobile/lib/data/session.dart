import 'dart:async';
import 'dart:convert';

import 'gateway.dart';
import 'models.dart';
import 'secure_store.dart';

/// Holds the token pair and refreshes it. Refresh tokens are single use and
/// presenting a used one revokes the whole session, so only one refresh runs
/// at a time and every other caller awaits it.
class SessionManager {
  SessionManager({required this._gateway, required this._store, DateTime Function()? clock})
    : _clock = clock ?? DateTime.now;

  static const storageKey = 'mapache.session';
  static const _expiryMargin = Duration(seconds: 30);

  final Gateway _gateway;
  final KeyValueStore _store;
  final DateTime Function() _clock;
  final _changes = StreamController<bool>.broadcast();

  TokenPair? _tokens;
  Future<String>? _inflight;

  Stream<bool> get changes => _changes.stream;
  bool get signedIn => _current != null;

  TokenPair? get _current {
    final tokens = _tokens;
    return tokens != null && tokens.refreshExpiresAt.isAfter(_clock()) ? tokens : null;
  }

  Future<void> load() async {
    final raw = await _store.read(storageKey);
    if (raw == null) return;
    try {
      _tokens = TokenPair.fromJson(jsonDecode(raw) as Map<String, dynamic>);
    } on FormatException {
      await _store.delete(storageKey);
    } on TypeError {
      await _store.delete(storageKey);
    }
    _changes.add(signedIn);
  }

  Future<void> signIn(String email, String password) async {
    final response = await _gateway.send('POST', '/api/auth/login', body: {'email': email, 'password': password});
    final data = Gateway.unwrap(response) as Map<String, dynamic>;
    await _save(TokenPair.fromResponse(data, _clock()));
  }

  Future<void> signOut() async {
    final pending = _inflight;
    if (pending != null) await pending.then((_) {}, onError: (_) {});
    final tokens = _tokens;
    await _save(null);
    if (tokens == null) return;
    try {
      await _gateway.send('POST', '/api/auth/logout', body: {'refresh_token': tokens.refreshToken});
    } on NetworkException {
      // The session still ends locally; the server expires it on its own.
    }
  }

  Future<String> accessToken({String? rejected}) {
    final tokens = _current;
    if (tokens == null) return Future.error(SessionExpiredException());
    if (rejected == null && _fresh(tokens)) return Future.value(tokens.accessToken);
    return _inflight ??= _refresh(rejected).whenComplete(() => _inflight = null);
  }

  bool _fresh(TokenPair tokens) => tokens.accessExpiresAt.subtract(_expiryMargin).isAfter(_clock());

  Future<String> _refresh(String? rejected) async {
    final tokens = _current;
    if (tokens == null) throw SessionExpiredException();
    // A refresh that finished while this caller waited already replaced the
    // token it was rejected with.
    if (_fresh(tokens) && tokens.accessToken != rejected) return tokens.accessToken;

    final response = await _gateway.send('POST', '/api/auth/refresh', body: {'refresh_token': tokens.refreshToken});
    if (response.statusCode == 401 || response.statusCode == 403) {
      await _save(null);
      throw SessionExpiredException();
    }
    final data = Gateway.unwrap(response) as Map<String, dynamic>;
    final next = TokenPair.fromResponse(data, _clock());
    await _save(next);
    return next.accessToken;
  }

  Future<void> _save(TokenPair? tokens) async {
    _tokens = tokens;
    if (tokens == null) {
      await _store.delete(storageKey);
    } else {
      await _store.write(storageKey, jsonEncode(tokens.toJson()));
    }
    _changes.add(signedIn);
  }

  Future<void> dispose() => _changes.close();
}
