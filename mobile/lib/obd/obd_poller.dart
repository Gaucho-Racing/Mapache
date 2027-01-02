import 'obd_plan.dart';

enum CarState { waiting, searching, answering }

/// Turns an [ObdPlan] into the list of questions the OBD board asks on its
/// own, and matches its answers back to the plan. Standard PIDs the car says
/// it lacks are left out, and requests nothing answers give their place to
/// ones the board had no room for.
class ObdPoller {
  ObdPoller({
    required List<ObdRequest> requests,
    required this.send,
    required this.onAnswer,
    DateTime Function()? clock,
  }) : _clock = clock ?? DateTime.now {
    for (final request in requests) {
      final address = _addressOf(request);
      if (address == null) continue;
      _questions.putIfAbsent(_key(address.$1, request.data), () => _Question(request, address.$1, address.$2));
    }
    _ordered = _questions.values.toList()..sortByPeriod();
  }

  /// The most the board keeps in one list.
  static const maxQuestions = 80;
  static const maxListLength = 1400;

  static const _discoveryTimeout = Duration(seconds: 6);
  static const _replaceEvery = Duration(seconds: 10);
  static const _resendEvery = Duration(seconds: 3);
  static const _boardTimeout = Duration(seconds: 4);

  final void Function(String line) send;
  final void Function(ObdRequest request, List<int> answer, int boardMicros) onAnswer;
  final DateTime Function() _clock;

  final _questions = <String, _Question>{};
  late final List<_Question> _ordered;
  final _dead = <_Question>{};
  final _answered = <_Question>{};

  /// PIDs the car listed, by the first PID of each range it answered for.
  final _supported = <int, Set<int>>{};
  DateTime? _discoveringSince;
  bool _discovered = false;

  List<_Question> _asked = const [];
  String? _list;
  DateTime? _listSentAt;
  DateTime? _listBuiltAt;
  DateTime? _heardAt;

  /// What the board last said of the car, or null while there is no OBD board.
  CarState? car;

  /// Answers a second, as the board counts them.
  int rate = 0;
  int get askedCount => _asked.length;
  int get answeredCount => _answered.length;

  bool get _hasStandard => _ordered.any((q) => q.pid != null);

  void connected() {
    car = null;
    rate = 0;
    _heardAt = null;
    _listSentAt = null;
    send('Xh');
  }

  /// Keeps the conversation going; called about once a second.
  void tick() {
    final now = _clock();
    if (_heardAt == null || now.difference(_heardAt!) > _boardTimeout) {
      car = null;
      rate = 0;
      send('Xh');
      return;
    }
    if (_discoveringSince case final since? when now.difference(since) > _discoveryTimeout) _finishDiscovery();
    final full = _listBuiltAt;
    if (_asked.any(_dead.contains) && full != null && now.difference(full) > _replaceEvery) _build();
  }

  void line(String line) {
    if (line.startsWith('O,')) {
      _answer(line.split(','));
    } else if (line.startsWith('# car fw=')) {
      _status(line);
    } else if (line.startsWith('# car none')) {
      car = null;
      rate = 0;
      _heardAt = null;
    }
  }

  void _status(String line) {
    final fields = {
      for (final part in line.split(' '))
        if (part.indexOf('=') case final at when at > 0) part.substring(0, at): part.substring(at + 1),
    };
    _heardAt = _clock();
    rate = int.tryParse(fields['rate'] ?? '') ?? 0;
    final was = car;
    final now = car = switch (fields['state']) {
      'ok' => CarState.answering,
      'search' => CarState.searching,
      _ => CarState.waiting,
    };
    if (now != CarState.answering) {
      _discoveringSince = null;
      _discovered = false;
      _dead.clear();
      _answered.clear();
    } else if (was != CarState.answering && _hasStandard) {
      _discover();
    }

    // Some cars stop answering their maker's questions once asked a standard
    // one, so a plan without any must replace the board's list right away.
    if (_list == null && (!_hasStandard || _discovered)) _build();
    final list = _list;
    if (list != null && fields['cfg'] != _checksum(list)) _sendList();
  }

  void _discover() {
    _supported.clear();
    _discoveringSince = _clock();
    send('XQ0,0,0100');
  }

  void _finishDiscovery() {
    _discoveringSince = null;
    _discovered = true;
    _build();
  }

  void _answer(List<String> fields) {
    if (fields.length < 5) return;
    final stamp = int.tryParse(fields[1]);
    final bytes = _bytes(fields[4]);
    if (stamp == null || bytes == null) return;
    final refused = bytes.isEmpty || bytes.first == 0x7F;
    if (_discoveringSince != null && fields[2] == '0' && _isSupportList(fields[3])) {
      _supportList(int.parse(fields[3].substring(2), radix: 16), refused ? const [] : bytes);
    }
    final question = _questions[_key(fields[2], fields[3])];
    if (question == null) return;
    if (refused) {
      if (!_answered.contains(question)) _dead.add(question);
      return;
    }
    _dead.remove(question);
    _answered.add(question);
    onAnswer(question.request, bytes, stamp);
  }

  static bool _isSupportList(String request) =>
      request.length == 4 && request.startsWith('01') && int.parse(request.substring(2), radix: 16) % 0x20 == 0;

  void _supportList(int base, List<int> answer) {
    if (answer.length >= 6) {
      final pids = _supported[base] = {
        for (var i = 0; i < 32; i++)
          if (answer[2 + i ~/ 8] >> (7 - i % 8) & 1 == 1) base + i + 1,
      };
      final next = base + 0x20;
      if (pids.contains(next) && _ordered.any((q) => (q.pid ?? 0) > next)) {
        send('XQ0,0,01${_hex(next, 2)}');
        return;
      }
      // The car has nothing past the last range it points to.
      for (var rest = next; rest < 0x100; rest += 0x20) {
        _supported[rest] = const {};
      }
    }
    _finishDiscovery();
  }

  bool _lacks(_Question question) {
    final pid = question.pid;
    if (pid == null) return false;
    final range = _supported[(pid - 1) & ~0x1F];
    return range != null && !range.contains(pid);
  }

  void _build() {
    final wanted = _ordered.where((q) => !_lacks(q)).toList();
    var asked = _fit(wanted);
    if (asked.length < wanted.length) {
      asked = _fit([...wanted.where((q) => !_dead.contains(q)), ...wanted.where(_dead.contains)]);
    }
    _asked = asked;
    _listBuiltAt = _clock();
    final list = _asked.map((q) => q.line).join(';');
    if (list.isEmpty || list == _list) return;
    _list = list;
    _listSentAt = null;
    _sendList();
  }

  static List<_Question> _fit(List<_Question> questions) {
    final fitting = <_Question>[];
    var length = 0;
    for (final q in questions) {
      length += q.line.length + 1;
      if (fitting.length == maxQuestions || length > maxListLength) break;
      fitting.add(q);
    }
    return fitting;
  }

  void _sendList() {
    final now = _clock();
    final sent = _listSentAt;
    if (sent != null && now.difference(sent) < _resendEvery) return;
    _listSentAt = now;
    send('XP${_checksum(_list!)};$_list');
  }

  /// FNV-1a, which is how the board names the list it holds.
  static String _checksum(String list) {
    var hash = 0x811C9DC5;
    for (final unit in list.codeUnits) {
      hash = ((hash ^ unit) * 0x01000193) & 0xFFFFFFFF;
    }
    return _hex(hash, 8).toLowerCase();
  }

  static String _key(String address, String data) => '$address/$data'.toUpperCase();

  /// How the board writes the addresses to ask and to listen on. "0" is the
  /// engine computer wherever the board found it. Null when it cannot reach it.
  static (String, String)? _addressOf(ObdRequest r) {
    final engine = r.extended ? r.messageId == 0x18DAF110 : r.messageId == 0x7E8;
    if (engine && r.txAddress == null && r.data.startsWith('01')) return ('0', '0');
    if (r.txAddress != null && r.rxAddress != null) {
      if (r.extended) return null;
      return ('${_hex(r.txId, 3)}${_hex(r.txAddress!, 2)}', '${_hex(r.messageId, 3)}${_hex(r.rxAddress!, 2)}');
    }
    final digits = r.extended ? 8 : 3;
    return (_hex(r.txId, digits), _hex(r.messageId, digits));
  }

  static String _hex(int value, int digits) => value.toRadixString(16).toUpperCase().padLeft(digits, '0');

  static List<int>? _bytes(String hex) {
    if (hex.length.isOdd) return null;
    final bytes = <int>[];
    for (var i = 0; i < hex.length; i += 2) {
      final byte = int.tryParse(hex.substring(i, i + 2), radix: 16);
      if (byte == null) return null;
      bytes.add(byte);
    }
    return bytes;
  }
}

class _Question {
  _Question(this.request, this.tx, String rx) : line = '$tx,$rx,${request.data},${request.periodMs}';

  final ObdRequest request;
  final String tx;
  final String line;

  /// The standard PID this asks the engine computer for, if it is one.
  late final int? pid = tx == '0' ? int.parse(request.data.substring(2), radix: 16) : null;
}

extension on List<_Question> {
  /// The quickest first, keeping the plan's order among equals, which a plain
  /// sort does not promise.
  void sortByPeriod() {
    final order = {for (final (i, q) in indexed) q: i};
    sort((a, b) {
      final period = a.request.periodMs.compareTo(b.request.periodMs);
      return period != 0 ? period : order[a]!.compareTo(order[b]!);
    });
  }
}
