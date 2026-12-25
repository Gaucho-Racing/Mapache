import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:geolocator/geolocator.dart';
import 'package:material_ui/material_ui.dart';

import '../data/gateway.dart';
import '../data/models.dart';
import '../data/phone_identity.dart';
import '../providers.dart';
import '../telemetry/backlog.dart';
import '../telemetry/mqtt_uploader.dart';
import '../telemetry/recorder.dart';
import '../telemetry/signal.dart';
import '../video/camera.dart';
import 'kit.dart';
import 'nav.dart';
import 'phone_panels.dart';
import 'theme.dart';
import 'video_panel.dart';

class RecordScreen extends ConsumerStatefulWidget {
  const RecordScreen({super.key, required this.org});

  final Organization org;

  @override
  ConsumerState<RecordScreen> createState() => _RecordScreenState();
}

class _RecordScreenState extends ConsumerState<RecordScreen> {
  final _registrationKey = GlobalKey();
  final _linksKey = GlobalKey();
  String? _vehicleId;

  Future<void> _refresh() async {
    final org = widget.org.id;
    ref.invalidate(devicesProvider(org));
    ref.invalidate(vehiclesProvider(org));
    ref.invalidate(permissionsProvider(org));
    await ref.read(devicesProvider(org).future);
  }

  @override
  Widget build(BuildContext context) {
    final org = widget.org.id;
    final identity = ref.watch(phoneIdentityProvider);
    final phone = ref.watch(thisPhoneProvider(org));
    final permissions = ref.watch(permissionsProvider(org));
    final vehicles = ref.watch(vehiclesProvider(org));
    final keys = ref.watch(storedKeysProvider(org));

    final sections = switch ((identity, phone, permissions, vehicles, keys)) {
      (AsyncError(:final error), _, _, _, _) ||
      (_, AsyncError(:final error), _, _, _) ||
      (_, _, AsyncError(:final error), _, _) ||
      (_, _, _, AsyncError(:final error), _) ||
      (_, _, _, _, AsyncError(:final error)) => (
        main: [
          FormError(errorMessage(error)),
          const SizedBox(height: 12),
          Btn(label: 'Try again', variant: BtnVariant.outline, onPressed: _refresh),
        ],
        side: const <Widget>[],
      ),
      (
        AsyncValue(value: final id?),
        AsyncValue(value: final device, hasValue: true),
        AsyncValue(value: final perms?),
        AsyncValue(value: final allVehicles?),
        AsyncValue(value: final held?),
      ) =>
        _content(id, device, perms, allVehicles, held),
      _ => (main: const [Padding(padding: EdgeInsets.only(top: 64), child: Loading())], side: const <Widget>[]),
    };
    final columns = sections.side.isNotEmpty && MediaQuery.sizeOf(context).width >= Layout.columns;

    return MapachePage(
      title: 'Record',
      maxWidth: columns ? Layout.widePage : Layout.page,
      child: Builder(
        builder: (context) => RefreshIndicator(
          color: Palette.foreground,
          backgroundColor: Palette.panelRaised,
          onRefresh: _refresh,
          child: ListView(
            padding: pagePadding(context, const EdgeInsets.fromLTRB(16, 8, 16, 24)),
            physics: const AlwaysScrollableScrollPhysics(),
            children: _arrange(sections, columns: columns),
          ),
        ),
      ),
    );
  }

  /// One column on a phone; side by side on a wide screen, as on an unfolded
  /// iPhone Duo, with the phone's setup to the right.
  List<Widget> _arrange(({List<Widget> main, List<Widget> side}) sections, {required bool columns}) {
    const gap = SizedBox(height: 16);
    final (:main, :side) = sections;
    if (!columns) return [...main, if (side.isNotEmpty) gap, ...side];
    Widget column(List<Widget> children) => Expanded(
      child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: children),
    );
    return [
      Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [column(main), const SizedBox(width: 16), column(side)],
      ),
    ];
  }

  ({List<Widget> main, List<Widget> side}) _content(
    PhoneIdentity identity,
    Device? device,
    Permissions permissions,
    List<Vehicle> allVehicles,
    Set<String> held,
  ) {
    final registration = RegistrationPanel(
      key: _registrationKey,
      org: widget.org,
      identity: identity,
      device: device,
      permissions: permissions,
      defaultName: defaultDeviceName(ref.watch(profileProvider).value?.firstName, identity.model),
    );
    if (device == null) return (main: [registration], side: const []);

    final recorder = ref.watch(recorderProvider);
    final linked = {for (final c in device.connections) c.vehicleId};
    final choices = allVehicles.where((v) => linked.contains(v.id) && held.contains(v.id) && !v.archived).toList();
    final selectedId = recorder.recording
        ? recorder.vehicleId
        : (choices.any((v) => v.id == _vehicleId) ? _vehicleId : choices.firstOrNull?.id);
    final selected = allVehicles.where((v) => v.id == selectedId).firstOrNull;
    final locked = recorder.recording || recorder.starting;
    final links = VehicleLinksPanel(key: _linksKey, org: widget.org, device: device, permissions: permissions);
    const gap = SizedBox(height: 16);

    final backlog = ref.watch(backlogProvider);
    final main = [
      if (!recorder.recording && !recorder.starting && backlog.pending > 0) ...[_BacklogNotice(backlog: backlog), gap],
      if (device.disabled) ...[
        const Notice(
          'This phone is disabled in this organization, so uploads are refused. Someone with Manage devices can enable it in Mapache on the web.',
          tone: Tone.warning,
        ),
        gap,
      ],
      Panel(
        title: 'Session',
        actions: recorder.recording
            ? const Tag('Live', variant: BadgeVariant.live, icon: Icons.circle)
            : const Tag('Idle', variant: BadgeVariant.outline),
        child: choices.isEmpty
            ? const Notice('Link this phone to a vehicle to start recording.')
            : Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  LabeledField(
                    label: 'Vehicle',
                    child: _VehicleSelect(
                      selected: selected,
                      enabled: !locked,
                      onTap: () => _pickVehicle(choices, selectedId),
                    ),
                  ),
                  const SizedBox(height: 16),
                  recorder.recording
                      ? Btn(
                          label: 'Stop recording',
                          leading: Icons.stop_rounded,
                          variant: BtnVariant.destructive,
                          size: BtnSize.lg,
                          expand: true,
                          onPressed: () => ref.read(recorderProvider.notifier).stop(),
                        )
                      : Btn(
                          label: recorder.starting ? 'Starting…' : 'Start recording',
                          leading: Icons.fiber_manual_record,
                          size: BtnSize.lg,
                          expand: true,
                          busy: recorder.starting,
                          onPressed: selectedId == null
                              ? null
                              : () => ref
                                    .read(recorderProvider.notifier)
                                    .start(deviceId: device.id, vehicleId: selectedId),
                        ),
                  if (recorder.error != null) ...[
                    const SizedBox(height: 12),
                    FormError(recorder.error!),
                    if (recorder.needsSettings) ...[
                      const SizedBox(height: 8),
                      Align(
                        alignment: Alignment.centerLeft,
                        child: Btn(
                          label: 'Open Settings',
                          variant: BtnVariant.outline,
                          size: BtnSize.sm,
                          onPressed: Geolocator.openAppSettings,
                        ),
                      ),
                    ],
                  ],
                ],
              ),
      ),
      if (choices.isNotEmpty) ...[
        if (VideoCamera.supported) ...[gap, const VideoPanel()],
        gap,
        _GpsPanel(latest: recorder.latest),
        gap,
        _UploadPanel(recorder: recorder),
        gap,
        _ReportsPanel(reports: recorder.reports),
      ],
    ];
    return (main: main, side: [links, gap, registration]);
  }

  Future<void> _pickVehicle(List<Vehicle> choices, String? selectedId) async {
    final picked = await showModalBottomSheet<String>(
      context: context,
      builder: (context) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            const Padding(
              padding: EdgeInsets.fromLTRB(20, 0, 20, 8),
              child: Text('Vehicle', style: TextStyle(fontSize: 14, fontWeight: FontWeight.w600)),
            ),
            for (final v in choices) _VehicleOption(vehicle: v, selected: v.id == selectedId),
            const SizedBox(height: 8),
          ],
        ),
      ),
    );
    if (picked != null) setState(() => _vehicleId = picked);
  }
}

/// Selected like the web sidebar's active item: a raised fill, a HUD bar on
/// the leading edge, and a HUD check.
class _BacklogNotice extends StatelessWidget {
  const _BacklogNotice({required this.backlog});

  final BacklogState backlog;

  @override
  Widget build(BuildContext context) {
    final count = '${backlog.pending} ${backlog.pending == 1 ? 'reading' : 'readings'}';
    return switch (backlog.link) {
      LinkState.connected => Notice('Uploading $count saved on this phone.', icon: Icons.cloud_upload_outlined),
      LinkState.refused => Notice(
        '$count saved on this phone could not upload: ${backlog.error ?? 'the broker refused the key'}.',
        tone: Tone.critical,
      ),
      _ when backlog.uploading => Notice(
        '$count saved on this phone. They upload automatically once the connection is back.',
        tone: Tone.warning,
        icon: Icons.cloud_off_outlined,
      ),
      _ => Notice('$count saved on this phone are waiting to upload.', icon: Icons.cloud_queue),
    };
  }
}

class _VehicleOption extends StatelessWidget {
  const _VehicleOption({required this.vehicle, required this.selected});

  final Vehicle vehicle;
  final bool selected;

  @override
  Widget build(BuildContext context) {
    final radius = BorderRadius.circular(Radii.lg);
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
      child: Material(
        color: selected ? Palette.hud.withValues(alpha: 0.08) : Colors.transparent,
        shape: RoundedRectangleBorder(
          borderRadius: radius,
          side: BorderSide(color: selected ? Palette.hud.withValues(alpha: 0.45) : Colors.transparent),
        ),
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: () => Navigator.pop(context, vehicle.id),
          child: IntrinsicHeight(
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Container(
                  width: 3,
                  margin: const EdgeInsets.symmetric(vertical: 10),
                  decoration: BoxDecoration(
                    color: selected ? Palette.hud : Colors.transparent,
                    borderRadius: BorderRadius.circular(2),
                  ),
                ),
                Expanded(
                  child: Padding(
                    padding: const EdgeInsets.fromLTRB(9, 12, 12, 12),
                    child: Row(
                      children: [
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                vehicle.name,
                                style: TextStyle(
                                  fontSize: 15,
                                  fontWeight: selected ? FontWeight.w600 : FontWeight.w500,
                                  color: selected ? Palette.foreground : Palette.mutedForeground,
                                ),
                              ),
                              const SizedBox(height: 2),
                              Text(
                                vehicle.slug,
                                style: mono(
                                  size: 12,
                                  color: selected ? Palette.mutedForeground : Palette.subtleForeground,
                                ),
                              ),
                            ],
                          ),
                        ),
                        if (selected) const Icon(Icons.check_circle, size: 20, color: Palette.hud),
                      ],
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _VehicleSelect extends StatelessWidget {
  const _VehicleSelect({required this.selected, required this.enabled, required this.onTap});

  final Vehicle? selected;
  final bool enabled;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Opacity(
    opacity: enabled ? 1 : 0.6,
    child: Material(
      color: Palette.inputFill,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(Radii.md),
        side: const BorderSide(color: Palette.borderStrong),
      ),
      child: InkWell(
        borderRadius: BorderRadius.circular(Radii.md),
        onTap: enabled ? onTap : null,
        child: SizedBox(
          height: 40,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 12),
            child: Row(
              children: [
                Expanded(child: Text(selected?.name ?? 'Choose a vehicle', style: const TextStyle(fontSize: 15))),
                if (selected != null) Text(selected!.slug, style: mono(size: 12, color: Palette.mutedForeground)),
                const SizedBox(width: 8),
                const Icon(Icons.unfold_more, size: 16, color: Palette.mutedForeground),
              ],
            ),
          ),
        ),
      ),
    ),
  );
}

class _GpsPanel extends StatelessWidget {
  const _GpsPanel({required this.latest});

  final Map<String, Signal> latest;

  String _fmt(String name, int digits) => latest[name]?.value.toStringAsFixed(digits) ?? '—';

  @override
  Widget build(BuildContext context) {
    final speed = latest[GpsSignals.speed]?.value;
    final fix = latest[GpsSignals.latitude];
    final age = fix == null ? null : DateTime.now().difference(DateTime.fromMicrosecondsSinceEpoch(fix.ts));
    return Panel(
      title: 'GPS',
      meta: age == null ? 'no fix' : 'phone.gps · ${age.inSeconds}s ago',
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              Text(speed == null ? '—' : (speed * 3.6).toStringAsFixed(1), style: display(size: 56)),
              const SizedBox(width: 8),
              Padding(
                padding: const EdgeInsets.only(bottom: 4),
                child: Text('km/h', style: mono(size: 13, color: Palette.mutedForeground)),
              ),
              const Spacer(),
              if (speed != null)
                Padding(
                  padding: const EdgeInsets.only(bottom: 4),
                  child: Text('${speed.toStringAsFixed(2)} m/s', style: mono(size: 12, color: Palette.mutedForeground)),
                ),
            ],
          ),
          const SizedBox(height: 16),
          StatGrid(
            cells: [
              ('Latitude', _fmt(GpsSignals.latitude, 6)),
              ('Longitude', _fmt(GpsSignals.longitude, 6)),
              ('Accuracy', latest[GpsSignals.accuracy] == null ? '—' : '±${_fmt(GpsSignals.accuracy, 1)} m'),
            ],
          ),
        ],
      ),
    );
  }
}

class _UploadPanel extends StatelessWidget {
  const _UploadPanel({required this.recorder});

  final RecorderState recorder;

  @override
  Widget build(BuildContext context) {
    final link = switch (recorder.link) {
      LinkState.connected => const StatusLabel(tone: Tone.good, label: 'Connected', icon: Icons.check_circle),
      LinkState.connecting => const StatusLabel(tone: Tone.warning, label: 'Connecting', icon: Icons.sync),
      LinkState.reconnecting => const StatusLabel(tone: Tone.warning, label: 'Reconnecting', icon: Icons.sync),
      LinkState.refused => const StatusLabel(tone: Tone.critical, label: 'Refused', icon: Icons.error),
      LinkState.stopped || null => const StatusLabel(tone: Tone.muted, label: 'Idle', icon: Icons.circle_outlined),
    };
    return Panel(
      title: 'Upload',
      actions: link,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          StatGrid(
            cells: [('Sent', '${recorder.sent}'), ('Queued', '${recorder.queued}'), ('Dropped', '${recorder.dropped}')],
          ),
          if (recorder.linkError != null && recorder.link != LinkState.connected) ...[
            const SizedBox(height: 12),
            recorder.link == LinkState.refused
                ? FormError(recorder.linkError!)
                : Notice(recorder.linkError!, tone: Tone.warning),
          ],
        ],
      ),
    );
  }
}

class _ReportsPanel extends StatelessWidget {
  const _ReportsPanel({required this.reports});

  final List<IngestReport> reports;

  String _time(DateTime t) =>
      '${t.hour.toString().padLeft(2, '0')}:${t.minute.toString().padLeft(2, '0')}:${t.second.toString().padLeft(2, '0')}';

  @override
  Widget build(BuildContext context) => Panel(
    title: 'Problems',
    meta: '${reports.length}',
    child: reports.isEmpty
        ? const Text('Nothing reported by ingest.', style: TextStyle(fontSize: 13, color: Palette.mutedForeground))
        : Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              for (final (i, r) in reports.indexed) ...[
                if (i > 0) const Padding(padding: EdgeInsets.symmetric(vertical: 8), child: Divider()),
                Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(_time(r.at.toLocal()), style: mono(size: 12, color: Palette.mutedForeground)),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(r.message, style: const TextStyle(fontSize: 13)),
                          if (r.retryAfter != null)
                            Text(
                              'Resending after ${r.retryAfter!.inMilliseconds} ms',
                              style: mono(size: 12, color: Palette.mutedForeground),
                            ),
                          for (final e in r.rowErrors.take(3))
                            Text(e, style: mono(size: 12, color: Palette.mutedForeground)),
                        ],
                      ),
                    ),
                  ],
                ),
              ],
            ],
          ),
  );
}
