DateTime? _time(Object? value) => value is String ? DateTime.parse(value) : null;

class TokenPair {
  const TokenPair({
    required this.accessToken,
    required this.accessExpiresAt,
    required this.refreshToken,
    required this.refreshExpiresAt,
  });

  factory TokenPair.fromResponse(Map<String, dynamic> json, DateTime now) => TokenPair(
    accessToken: json['access_token'] as String,
    accessExpiresAt: now.add(Duration(seconds: (json['expires_in'] as num).toInt())),
    refreshToken: json['refresh_token'] as String,
    refreshExpiresAt: DateTime.parse(json['refresh_expires_at'] as String),
  );

  factory TokenPair.fromJson(Map<String, dynamic> json) => TokenPair(
    accessToken: json['access_token'] as String,
    accessExpiresAt: DateTime.parse(json['access_expires_at'] as String),
    refreshToken: json['refresh_token'] as String,
    refreshExpiresAt: DateTime.parse(json['refresh_expires_at'] as String),
  );

  final String accessToken;
  final DateTime accessExpiresAt;
  final String refreshToken;
  final DateTime refreshExpiresAt;

  Map<String, dynamic> toJson() => {
    'access_token': accessToken,
    'access_expires_at': accessExpiresAt.toUtc().toIso8601String(),
    'refresh_token': refreshToken,
    'refresh_expires_at': refreshExpiresAt.toUtc().toIso8601String(),
  };
}

class Profile {
  const Profile({required this.id, required this.email, this.firstName, this.lastName});

  factory Profile.fromJson(Map<String, dynamic> json) => Profile(
    id: json['entity_id'] as String,
    email: (json['entity'] as Map<String, dynamic>)['email'] as String,
    firstName: json['first_name'] as String?,
    lastName: json['last_name'] as String?,
  );

  final String id;
  final String email;
  final String? firstName;
  final String? lastName;

  String get displayName {
    final name = [firstName, lastName].whereType<String>().where((s) => s.isNotEmpty).join(' ');
    return name.isEmpty ? email : name;
  }
}

class Organization {
  const Organization({required this.id, required this.slug, required this.name});

  factory Organization.fromJson(Map<String, dynamic> json) =>
      Organization(id: json['id'] as String, slug: json['slug'] as String, name: json['name'] as String);

  final String id;
  final String slug;
  final String name;
}

class Permissions {
  const Permissions({required this.owner, required this.permissions});

  factory Permissions.fromJson(Map<String, dynamic> json) => Permissions(
    owner: json['owner'] as bool? ?? false,
    permissions: ((json['permissions'] as List?) ?? const []).cast<String>().toSet(),
  );

  final bool owner;
  final Set<String> permissions;

  bool can(String permission) => owner || permissions.contains(permission);
  bool get canManageDevices => can('devices.manage');
}

class Vehicle {
  const Vehicle({required this.id, required this.slug, required this.name, this.archivedAt});

  factory Vehicle.fromJson(Map<String, dynamic> json) => Vehicle(
    id: json['id'] as String,
    slug: json['slug'] as String,
    name: json['name'] as String,
    archivedAt: _time(json['archived_at']),
  );

  final String id;
  final String slug;
  final String name;
  final DateTime? archivedAt;

  bool get archived => archivedAt != null;
}

class Connection {
  const Connection({required this.deviceId, required this.vehicleId, required this.keyId});

  factory Connection.fromJson(Map<String, dynamic> json) => Connection(
    deviceId: json['device_id'] as String,
    vehicleId: json['vehicle_id'] as String,
    keyId: (json['key'] as Map<String, dynamic>)['id'] as String,
  );

  final String deviceId;
  final String vehicleId;
  final String keyId;
}

class Device {
  const Device({
    required this.id,
    required this.kind,
    required this.name,
    required this.hardwareId,
    required this.disabledAt,
    required this.connections,
  });

  factory Device.fromJson(Map<String, dynamic> json) => Device(
    id: json['id'] as String,
    kind: json['kind'] as String,
    name: json['name'] as String,
    hardwareId: json['hardware_id'] as String?,
    disabledAt: _time(json['disabled_at']),
    connections: ((json['connections'] as List?) ?? const [])
        .map((c) => Connection.fromJson(c as Map<String, dynamic>))
        .toList(),
  );

  final String id;
  final String kind;
  final String name;
  final String? hardwareId;
  final DateTime? disabledAt;
  final List<Connection> connections;

  bool get disabled => disabledAt != null;
}

class ConnectedKey {
  const ConnectedKey({required this.connection, required this.apiKey});

  factory ConnectedKey.fromJson(Map<String, dynamic> json) => ConnectedKey(
    connection: Connection.fromJson(json['connection'] as Map<String, dynamic>),
    apiKey: json['api_key'] as String,
  );

  final Connection connection;
  final String apiKey;
}
