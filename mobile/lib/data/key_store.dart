import 'secure_store.dart';

/// Upload keys are shown once by core, so the only copy lives here, one per
/// device and vehicle connection.
class UploadKeyStore {
  UploadKeyStore(this._store);

  final KeyValueStore _store;

  String _name(String deviceId, String vehicleId) => 'mapache.key.$deviceId.$vehicleId';

  Future<String?> read(String deviceId, String vehicleId) => _store.read(_name(deviceId, vehicleId));

  Future<void> save(String deviceId, String vehicleId, String apiKey) =>
      _store.write(_name(deviceId, vehicleId), apiKey);

  Future<void> delete(String deviceId, String vehicleId) => _store.delete(_name(deviceId, vehicleId));
}

/// The part of `mpk_<ulid>.<secret>` before the dot.
String keyIdOf(String apiKey) {
  final dot = apiKey.indexOf('.');
  if (!apiKey.startsWith('mpk_') || dot <= 4 || dot == apiKey.length - 1) {
    throw FormatException('not a Mapache API key');
  }
  return apiKey.substring(0, dot);
}
