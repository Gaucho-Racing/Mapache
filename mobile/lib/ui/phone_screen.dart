import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../data/api.dart';
import '../data/gateway.dart';
import '../data/models.dart';
import '../data/phone_identity.dart';
import '../providers.dart';
import '../telemetry/recorder.dart';
import 'kit.dart';
import 'theme.dart';

class PhoneScreen extends ConsumerWidget {
  const PhoneScreen({super.key, required this.org});

  final Organization org;

  Future<void> _refresh(WidgetRef ref) async {
    ref.invalidate(devicesProvider(org.id));
    ref.invalidate(vehiclesProvider(org.id));
    ref.invalidate(permissionsProvider(org.id));
    await ref.read(devicesProvider(org.id).future);
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final identity = ref.watch(phoneIdentityProvider);
    final phone = ref.watch(thisPhoneProvider(org.id));
    final permissions = ref.watch(permissionsProvider(org.id));
    return RefreshIndicator(
      color: Palette.foreground,
      backgroundColor: Palette.panelRaised,
      onRefresh: () => _refresh(ref),
      child: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          switch ((identity, phone, permissions)) {
            (AsyncError(:final error), _, _) ||
            (_, AsyncError(:final error), _) ||
            (_, _, AsyncError(:final error)) => Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                FormError(errorMessage(error)),
                const SizedBox(height: 12),
                Btn(label: 'Try again', variant: BtnVariant.outline, onPressed: () => _refresh(ref)),
              ],
            ),
            (
              AsyncValue(value: final id?),
              AsyncValue(value: final device, hasValue: true),
              AsyncValue(value: final perms?),
            ) =>
              Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  _RegistrationPanel(
                    org: org,
                    identity: id,
                    device: device,
                    permissions: perms,
                    defaultName: defaultDeviceName(ref.watch(profileProvider).value?.firstName, id.model),
                  ),
                  if (device != null) ...[
                    const SizedBox(height: 16),
                    _VehiclesPanel(org: org, device: device, permissions: perms),
                  ],
                ],
              ),
            _ => const Padding(padding: EdgeInsets.only(top: 64), child: Loading()),
          },
        ],
      ),
    );
  }
}

class _RegistrationPanel extends ConsumerStatefulWidget {
  const _RegistrationPanel({
    required this.org,
    required this.identity,
    required this.device,
    required this.permissions,
    required this.defaultName,
  });

  final Organization org;
  final PhoneIdentity identity;
  final String defaultName;
  final Device? device;
  final Permissions permissions;

  @override
  ConsumerState<_RegistrationPanel> createState() => _RegistrationPanelState();
}

class _RegistrationPanelState extends ConsumerState<_RegistrationPanel> {
  late final _name = TextEditingController(text: widget.defaultName);
  bool _edited = false;
  bool _busy = false;

  @override
  void didUpdateWidget(covariant _RegistrationPanel old) {
    super.didUpdateWidget(old);
    if (!_edited && widget.defaultName != old.defaultName) _name.text = widget.defaultName;
  }

  String? _error;

  @override
  void dispose() {
    _name.dispose();
    super.dispose();
  }

  Future<void> _register() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref
          .read(apiProvider)
          .registerPhone(widget.org.id, name: _name.text.trim(), hardwareId: widget.identity.hardwareId);
    } on DeviceAlreadyRegistered {
      // The organization already has this phone; the refreshed list adopts it.
    } on Exception catch (e) {
      if (mounted) setState(() => _error = errorMessage(e));
    }
    ref.invalidate(devicesProvider(widget.org.id));
    if (mounted) setState(() => _busy = false);
  }

  @override
  Widget build(BuildContext context) {
    final device = widget.device;
    final hardware = Text(
      widget.identity.hardwareId,
      style: mono(size: 11, color: Palette.subtleForeground),
      overflow: TextOverflow.ellipsis,
    );
    if (device != null) {
      return Panel(
        title: 'Registration',
        actions: device.disabled
            ? const Tag('Disabled', variant: BadgeVariant.warning, icon: Icons.block)
            : const Tag('Registered', variant: BadgeVariant.live, icon: Icons.check),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                const Icon(Icons.smartphone_outlined, size: 28, color: Palette.mutedForeground),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(device.name, style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w600)),
                      const SizedBox(height: 2),
                      hardware,
                    ],
                  ),
                ),
              ],
            ),
            if (device.disabled) ...[
              const SizedBox(height: 12),
              const Notice(
                'This phone is disabled in this organization, so it cannot upload. Someone with Manage devices can enable it on its device page in Mapache on the web.',
                tone: Tone.warning,
              ),
            ],
          ],
        ),
      );
    }
    final canManage = widget.permissions.canManageDevices;
    return Panel(
      title: 'Registration',
      actions: const Tag('Not registered', variant: BadgeVariant.outline),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          const Text(
            'Register this phone as a device in this organization to upload telemetry from it.',
            style: TextStyle(fontSize: 14, color: Palette.mutedForeground, height: 1.45),
          ),
          const SizedBox(height: 4),
          hardware,
          const SizedBox(height: 16),
          if (!canManage)
            const Notice(
              'Registering a phone needs the Manage devices permission. Ask an admin in this organization to grant it.',
            )
          else ...[
            LabeledField(
              label: 'Device name',
              child: TextField(
                controller: _name,
                enabled: !_busy,
                maxLength: 100,
                buildCounter: _noCounter,
                onChanged: (_) => _edited = true,
              ),
            ),
            if (_error != null) ...[const SizedBox(height: 12), FormError(_error!)],
            const SizedBox(height: 16),
            Btn(label: 'Register phone', busy: _busy, expand: true, onPressed: _register),
          ],
        ],
      ),
    );
  }
}

/// "Bharat's iPhone 17 Pro", or just the model without a first name.
String defaultDeviceName(String? firstName, String model) {
  final first = firstName?.trim() ?? '';
  final name = first.isEmpty ? model : "$first's $model";
  return name.length <= 100 ? name : model;
}

Widget? _noCounter(
  BuildContext context, {
  required int currentLength,
  required bool isFocused,
  required int? maxLength,
}) => null;

class _VehiclesPanel extends ConsumerStatefulWidget {
  const _VehiclesPanel({required this.org, required this.device, required this.permissions});

  final Organization org;
  final Device device;
  final Permissions permissions;

  @override
  ConsumerState<_VehiclesPanel> createState() => _VehiclesPanelState();
}

class _VehiclesPanelState extends ConsumerState<_VehiclesPanel> {
  String? _busyVehicle;
  String? _error;

  Future<void> _run(String vehicleId, Future<void> Function() action) async {
    setState(() {
      _busyVehicle = vehicleId;
      _error = null;
    });
    try {
      await action();
    } on Exception catch (e) {
      if (mounted) setState(() => _error = errorMessage(e));
    }
    ref.invalidate(devicesProvider(widget.org.id));
    if (mounted) setState(() => _busyVehicle = null);
  }

  Future<void> _link(Vehicle v) => _run(v.id, () async {
    final connected = await ref.read(apiProvider).connect(widget.org.id, v.id, widget.device.id);
    await ref.read(keyStoreProvider).save(widget.device.id, v.id, connected.apiKey);
  });

  Future<void> _replaceKey(Vehicle v) => _run(v.id, () async {
    final connected = await ref.read(apiProvider).replaceKey(widget.org.id, v.id, widget.device.id);
    await ref.read(keyStoreProvider).save(widget.device.id, v.id, connected.apiKey);
  });

  Future<void> _unlink(Vehicle v) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text('Unlink ${v.name}?'),
        content: const Text(
          'This phone stops uploading for this vehicle and its upload key is revoked. Signals already collected are kept, and you can link it again later.',
        ),
        actionsPadding: const EdgeInsets.fromLTRB(24, 0, 24, 20),
        actions: [
          Btn(label: 'Cancel', variant: BtnVariant.outline, onPressed: () => Navigator.pop(context, false)),
          Btn(label: 'Unlink', variant: BtnVariant.destructive, onPressed: () => Navigator.pop(context, true)),
        ],
      ),
    );
    if (confirmed != true) return;
    final recorder = ref.read(recorderProvider);
    if (recorder.recording && recorder.vehicleId == v.id) await ref.read(recorderProvider.notifier).stop();
    await _run(v.id, () async {
      await ref.read(apiProvider).disconnect(widget.org.id, v.id, widget.device.id);
      await ref.read(keyStoreProvider).delete(widget.device.id, v.id);
    });
  }

  @override
  Widget build(BuildContext context) {
    final vehicles = ref.watch(vehiclesProvider(widget.org.id));
    final keys = ref.watch(storedKeysProvider(widget.org.id)).value ?? const <String>{};
    final linked = {for (final c in widget.device.connections) c.vehicleId};
    final canManage = widget.permissions.canManageDevices;
    final idle = _busyVehicle == null;
    return Panel(
      title: 'Vehicles',
      meta: '${linked.length} linked',
      padded: false,
      child: switch (vehicles) {
        AsyncError(:final error) => Padding(padding: const EdgeInsets.all(16), child: FormError(errorMessage(error))),
        AsyncValue(value: final list?) => Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (!canManage || _error != null)
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
                child: _error != null
                    ? FormError(_error!)
                    : const Notice('Linking vehicles needs the Manage devices permission.'),
              ),
            if (list.where((v) => !v.archived || linked.contains(v.id)).isEmpty)
              const Padding(
                padding: EdgeInsets.fromLTRB(16, 0, 16, 16),
                child: Notice('This organization has no vehicles yet. Add one in Mapache on the web.'),
              ),
            for (final (i, v) in list.where((v) => !v.archived || linked.contains(v.id)).indexed) ...[
              if (i > 0) const Divider(),
              _VehicleRow(
                vehicle: v,
                linked: linked.contains(v.id),
                hasKey: keys.contains(v.id),
                busy: _busyVehicle == v.id,
                enabled: canManage && idle && !widget.device.disabled,
                canUnlink: canManage && idle,
                onLink: () => _link(v),
                onUnlink: () => _unlink(v),
                onReplaceKey: () => _replaceKey(v),
              ),
            ],
          ],
        ),
        _ => const Padding(padding: EdgeInsets.all(24), child: Loading()),
      },
    );
  }
}

class _VehicleRow extends StatelessWidget {
  const _VehicleRow({
    required this.vehicle,
    required this.linked,
    required this.hasKey,
    required this.busy,
    required this.enabled,
    required this.canUnlink,
    required this.onLink,
    required this.onUnlink,
    required this.onReplaceKey,
  });

  final Vehicle vehicle;
  final bool linked;
  final bool hasKey;
  final bool busy;
  final bool enabled;
  final bool canUnlink;
  final VoidCallback onLink;
  final VoidCallback onUnlink;
  final VoidCallback onReplaceKey;

  @override
  Widget build(BuildContext context) {
    final Widget status;
    if (!linked) {
      status = Text(vehicle.slug, style: mono(size: 12, color: Palette.mutedForeground));
    } else if (vehicle.archived) {
      status = const StatusLabel(tone: Tone.muted, label: 'Linked · archived', icon: Icons.archive_outlined);
    } else if (hasKey) {
      status = const StatusLabel(tone: Tone.good, label: 'Linked', icon: Icons.check_circle);
    } else {
      status = const StatusLabel(tone: Tone.warning, label: 'Upload key missing', icon: Icons.key_off_outlined);
    }
    final Widget trailing;
    if (busy) {
      trailing = const SizedBox(width: 32, child: Loading());
    } else if (!linked) {
      trailing = Btn(
        label: 'Link',
        leading: Icons.link,
        variant: BtnVariant.outline,
        size: BtnSize.sm,
        onPressed: enabled ? onLink : null,
      );
    } else {
      trailing = Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (!hasKey && !vehicle.archived) ...[
            Btn(
              label: 'Replace key',
              variant: BtnVariant.outline,
              size: BtnSize.sm,
              onPressed: enabled ? onReplaceKey : null,
            ),
            const SizedBox(width: 8),
          ],
          Btn(
            label: 'Unlink',
            variant: BtnVariant.destructive,
            size: BtnSize.sm,
            onPressed: canUnlink ? onUnlink : null,
          ),
        ],
      );
    }
    return SettingRow(title: vehicle.name, description: status, trailing: trailing);
  }
}
