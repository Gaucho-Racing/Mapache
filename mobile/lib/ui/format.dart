String count(int n) {
  final digits = n.abs().toString();
  final grouped = StringBuffer();
  for (var i = 0; i < digits.length; i++) {
    if (i > 0 && (digits.length - i) % 3 == 0) grouped.write(',');
    grouped.write(digits[i]);
  }
  return '${n < 0 ? '-' : ''}$grouped';
}

String bytes(num n) {
  const units = ['B', 'KB', 'MB', 'GB'];
  var value = n.toDouble();
  var unit = 0;
  while (value >= 1000 && unit < units.length - 1) {
    value /= 1000;
    unit++;
  }
  return unit == 0 ? '${value.round()} B' : '${value.toStringAsFixed(value < 10 ? 1 : 0)} ${units[unit]}';
}

String rate(double perSecond, {String unit = ''}) {
  if (perSecond <= 0) return '—';
  final value = perSecond >= 1000
      ? '${(perSecond / 1000).toStringAsFixed(1)}k'
      : perSecond.toStringAsFixed(perSecond < 10 ? 1 : 0);
  return '$value$unit/s';
}

String byteRate(double perSecond) => perSecond <= 0 ? '—' : '${bytes(perSecond)}/s';

/// A rough time left: '45s', '3m 05s', '1h 02m'. Null means nothing is moving.
String eta(Duration? d) {
  if (d == null) return '—';
  if (d == Duration.zero) return 'Done';
  final s = d.inSeconds;
  String two(int n) => n.toString().padLeft(2, '0');
  if (s < 60) return '${s < 1 ? 1 : s}s';
  if (s < 3600) return '${s ~/ 60}m ${two(s % 60)}s';
  return '${s ~/ 3600}h ${two(s % 3600 ~/ 60)}m';
}

String elapsed(Duration d) {
  final s = d.inSeconds;
  String two(int n) => n.toString().padLeft(2, '0');
  if (s < 3600) return '${s ~/ 60}:${two(s % 60)}';
  return '${s ~/ 3600}:${two(s % 3600 ~/ 60)}:${two(s % 60)}';
}

String ago(DateTime t, [DateTime? now]) {
  final d = (now ?? DateTime.now()).difference(t);
  if (d.inSeconds < 5) return 'just now';
  if (d.inMinutes < 1) return '${d.inSeconds}s ago';
  if (d.inHours < 1) return '${d.inMinutes}m ago';
  if (d.inDays < 1) return '${d.inHours}h ago';
  return '${d.inDays}d ago';
}

String clock(DateTime t) {
  const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  String two(int n) => n.toString().padLeft(2, '0');
  final l = t.toLocal();
  return '${months[l.month - 1]} ${l.day} · ${two(l.hour)}:${two(l.minute)}';
}
