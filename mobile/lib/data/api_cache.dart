import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:path/path.dart' as p;
import 'package:path_provider/path_provider.dart';

/// The last answer to each read the app makes, so it can start and show the
/// organization without a connection. Cleared on sign-out.
class ApiCache {
  ApiCache(this._file, this._entries);

  final File _file;
  final Map<String, dynamic> _entries;
  Future<void> _writing = Future.value();

  static Future<ApiCache> open() async {
    final dir = await getApplicationSupportDirectory();
    final file = File(p.join(dir.path, 'api_cache.json'));
    var entries = <String, dynamic>{};
    try {
      if (await file.exists()) entries = jsonDecode(await file.readAsString()) as Map<String, dynamic>;
    } on FormatException {
      await file.delete();
    } on TypeError {
      await file.delete();
    }
    return ApiCache(file, entries);
  }

  bool has(String key) => _entries[key] is Map<String, dynamic>;

  dynamic read(String key) => (_entries[key] as Map<String, dynamic>?)?['data'];

  DateTime? savedAt(String key) {
    final at = (_entries[key] as Map<String, dynamic>?)?['at'];
    return at is String ? DateTime.tryParse(at) : null;
  }

  void write(String key, dynamic data) {
    _entries[key] = {'at': DateTime.now().toUtc().toIso8601String(), 'data': data};
    unawaited(_flush());
  }

  Future<void> clear() {
    _entries.clear();
    return _flush();
  }

  /// Writes go through a temporary file so a crash never leaves half a cache.
  Future<void> _flush() {
    final snapshot = jsonEncode(_entries);
    return _writing = _writing
        .then((_) async {
          final tmp = File('${_file.path}.tmp');
          await tmp.writeAsString(snapshot, flush: true);
          await tmp.rename(_file.path);
        })
        .catchError((Object _) {});
  }
}
