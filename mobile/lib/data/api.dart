import '../obd/obd_plan.dart';
import 'api_cache.dart';
import 'gateway.dart';
import 'models.dart';
import 'session.dart';

/// The core endpoints the app uses, authenticated with the user's session.
class MapacheApi {
  MapacheApi(this._gateway, this._session, [this._cache]);

  final Gateway _gateway;
  final SessionManager _session;
  final ApiCache? _cache;

  Future<dynamic> _request(String method, String path, {Object? body}) async {
    final token = await _session.accessToken();
    var response = await _gateway.send(method, path, body: body, token: token);
    if (response.statusCode == 401) {
      final retried = await _session.accessToken(rejected: token);
      response = await _gateway.send(method, path, body: body, token: retried);
      if (response.statusCode == 401) {
        await _session.signOut();
        throw SessionExpiredException();
      }
    }
    return Gateway.unwrap(response);
  }

  /// Reads fall back to the last answer when Mapache cannot be reached, so
  /// the app works offline with what it saw last.
  Future<dynamic> _read(String path) async {
    try {
      final data = await _request('GET', path);
      _cache?.write(path, data);
      return data;
    } on NetworkException {
      final cache = _cache;
      if (cache == null || !cache.has(path)) rethrow;
      return cache.read(path);
    }
  }

  List<Map<String, dynamic>> _list(dynamic data) => (data as List? ?? const []).cast<Map<String, dynamic>>();

  String _org(String orgId) => '/api/core/orgs/${Uri.encodeComponent(orgId)}';

  String _connection(String orgId, String vehicleId, String deviceId) =>
      '${_org(orgId)}/vehicles/${Uri.encodeComponent(vehicleId)}/devices/${Uri.encodeComponent(deviceId)}';

  Future<Profile> me() async => Profile.fromJson(await _read('/api/core/users/@me') as Map<String, dynamic>);

  Future<List<Organization>> organizations() async =>
      _list(await _read('/api/core/orgs')).map(Organization.fromJson).toList();

  Future<Permissions> permissions(String orgId) async =>
      Permissions.fromJson(await _read('${_org(orgId)}/permissions') as Map<String, dynamic>);

  Future<List<Vehicle>> vehicles(String orgId) async =>
      _list(await _read('${_org(orgId)}/vehicles')).map(Vehicle.fromJson).toList();

  Future<ObdPlan> obdPlan(String orgId, String vehicleId) async => ObdPlan.fromJson(
    await _read('${_org(orgId)}/vehicles/${Uri.encodeComponent(vehicleId)}/obd-plan') as Map<String, dynamic>,
  );

  Future<List<Device>> devices(String orgId) async =>
      _list(await _read('${_org(orgId)}/devices')).map(Device.fromJson).toList();

  /// Registers this phone. A 409 carrying `device` means the organization
  /// already has it, and [DeviceAlreadyRegistered] hands that device back.
  Future<Device> registerPhone(String orgId, {required String name, required String hardwareId}) async {
    try {
      final data = await _request(
        'POST',
        '${_org(orgId)}/devices',
        body: {'kind': 'mobile', 'name': name, 'hardware_id': hardwareId},
      );
      return Device.fromJson(data as Map<String, dynamic>);
    } on ApiException catch (e) {
      final existing = e.data?['device'];
      if (e.status == 409 && existing is Map<String, dynamic>) {
        throw DeviceAlreadyRegistered(Device.fromJson(existing), e.message);
      }
      rethrow;
    }
  }

  Future<ConnectedKey> connect(String orgId, String vehicleId, String deviceId) async =>
      ConnectedKey.fromJson(await _request('PUT', _connection(orgId, vehicleId, deviceId)) as Map<String, dynamic>);

  Future<ConnectedKey> replaceKey(String orgId, String vehicleId, String deviceId) async => ConnectedKey.fromJson(
    await _request('POST', '${_connection(orgId, vehicleId, deviceId)}/key') as Map<String, dynamic>,
  );

  Future<void> disconnect(String orgId, String vehicleId, String deviceId) async {
    await _request('DELETE', _connection(orgId, vehicleId, deviceId));
  }
}

class DeviceAlreadyRegistered implements Exception {
  DeviceAlreadyRegistered(this.device, this.message);

  final Device device;
  final String message;

  @override
  String toString() => message;
}
