import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../data/api.dart';
import '../data/gateway.dart';
import '../data/models.dart';
import '../data/phone_identity.dart';
import '../providers.dart';
import '../telemetry/recorder.dart';
import 'theme.dart';
import 'widgets.dart';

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
      onRefresh: () => _refresh(ref),
      child: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          switch ((identity, phone, permissions)) {
            (AsyncError(:final error), _, _) ||
            (_, AsyncError(:final error), _) ||
            (_, _, AsyncError(:final error)) => Message(
              errorMessage(error),
              action: OutlinedButton(onPressed: () => _refresh(ref), child: const Text('Try again')),
            ),
            (AsyncData(value: final id), AsyncData(value: final device), AsyncData(value: final perms)) => Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                _RegistrationPanel(org: org, identity: id, device: device, permissions: perms),
                if (device != null) ...[
                  const SizedBox(height: 16),
                  _VehiclesPanel(org: org, device: device, permissions: perms),
                ],
              ],
            ),
            _ => const Padding(padding: EdgeInsets.only(top: 48), child: Loading()),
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
  });

  final Organization org;
  final PhoneIdentity identity;
  final Device? device;
  final Permissions permissions;

  @override
  ConsumerState<_RegistrationPanel> createState() => _RegistrationPanelState();
}

class _RegistrationPanelState extends ConsumerState<_RegistrationPanel> {
  late final _name = TextEditingController(text: widget.identity.model);
  bool _busy = false;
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
    final idLine = Text(widget.identity.hardwareId, style: mono(size: 11, color: Palette.muted));
    if (device != null) {
      return Panel(
        title: 'This phone',
        trailing: device.disabled
            ? const StatusLabel(tone: Tone.warning, label: 'Disabled', icon: Icons.block)
            : const StatusLabel(tone: Tone.good, label: 'Registered', icon: Icons.check_circle),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(device.name, style: Theme.of(context).textTheme.titleMedium),
            const SizedBox(height: 4),
            idLine,
            if (device.disabled) ...[
              const SizedBox(height: 12),
              const Message(
                'This phone is disabled in this organization, so it cannot upload. '
                'Someone with Manage devices can enable it on the device page in Mapache on the web.',
                tone: Tone.warning,
              ),
            ],
          ],
        ),
      );
    }
    return Panel(
      title: 'This phone',
      trailing: const StatusLabel(tone: Tone.muted, label: 'Not registered', icon: Icons.radio_button_unchecked),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          idLine,
          const SizedBox(height: 12),
          if (!widget.permissions.canManageDevices)
            const Message(
              'Registering a phone needs the Manage devices permission in this organization. '
              'Ask an admin to grant it or register the phone for you.',
              tone: Tone.muted,
            )
          else ...[
            TextField(
              controller: _name,
              enabled: !_busy,
              maxLength: 100,
              decoration: const InputDecoration(labelText: 'Device name', counterText: ''),
            ),
            if (_error != null) ...[const SizedBox(height: 12), Message(_error!)],
            const SizedBox(height: 12),
            FilledButton(onPressed: _busy ? null : _register, child: const Text('Register')),
          ],
        ],
      ),
    );
  }
}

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
          'This phone stops uploading for this vehicle and its upload key is revoked. '
          'Signals already collected are kept. You can link it again later.',
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context, false), child: const Text('Cancel')),
          FilledButton(
            style: FilledButton.styleFrom(backgroundColor: Palette.critical),
            onPressed: () => Navigator.pop(context, true),
            child: const Text('Unlink'),
          ),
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
    return Panel(
      title: 'Vehicles',
      child: switch (vehicles) {
        AsyncError(:final error) => Message(errorMessage(error)),
        AsyncData(value: final list) => Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (!canManage)
              const Padding(
                padding: EdgeInsets.only(bottom: 12),
                child: Message('Linking vehicles needs the Manage devices permission.', tone: Tone.muted),
              ),
            if (_error != null) Padding(padding: const EdgeInsets.only(bottom: 12), child: Message(_error!)),
            if (list.where((v) => !v.archived || linked.contains(v.id)).isEmpty)
              const Message('This organization has no vehicles yet. Add one in Mapache on the web.', tone: Tone.muted),
            for (final v in list.where((v) => !v.archived || linked.contains(v.id)))
              _VehicleRow(
                vehicle: v,
                linked: linked.contains(v.id),
                hasKey: keys.contains(v.id),
                busy: _busyVehicle == v.id,
                enabled: canManage && _busyVehicle == null && !widget.device.disabled,
                canUnlink: canManage && _busyVehicle == null,
                onLink: () => _link(v),
                onUnlink: () => _unlink(v),
                onReplaceKey: () => _replaceKey(v),
              ),
          ],
        ),
        _ => const Loading(),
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
      status = Text('Not linked', style: TextStyle(color: Palette.muted, fontSize: 13));
    } else if (vehicle.archived) {
      status = const StatusLabel(tone: Tone.muted, label: 'Linked · archived', icon: Icons.archive_outlined);
    } else if (hasKey) {
      status = const StatusLabel(tone: Tone.good, label: 'Linked', icon: Icons.link);
    } else {
      status = const StatusLabel(tone: Tone.warning, label: 'Key missing on this phone', icon: Icons.key_off_outlined);
    }
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 8),
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(vehicle.name, style: Theme.of(context).textTheme.bodyLarge),
                const SizedBox(height: 2),
                status,
              ],
            ),
          ),
          if (busy)
            const SizedBox.square(dimension: 20, child: CircularProgressIndicator(strokeWidth: 2))
          else if (!linked)
            OutlinedButton(onPressed: enabled ? onLink : null, child: const Text('Link'))
          else
            Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                if (!hasKey && !vehicle.archived)
                  Padding(
                    padding: const EdgeInsets.only(right: 8),
                    child: OutlinedButton(onPressed: enabled ? onReplaceKey : null, child: const Text('Replace key')),
                  ),
                OutlinedButton(
                  style: OutlinedButton.styleFrom(foregroundColor: Palette.critical),
                  onPressed: canUnlink ? onUnlink : null,
                  child: const Text('Unlink'),
                ),
              ],
            ),
        ],
      ),
    );
  }
}
