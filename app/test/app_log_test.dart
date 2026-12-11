import 'package:click_spirit/util/app_log.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  setUp(() {
    AppLog.clear();
    AppLog.debugEnabled = true;
    AppLog.sink = null;
  });

  test('every level is kept with its tag and message', () {
    AppLog.d('home', 'debug line');
    AppLog.i('home', 'info line');
    AppLog.w('home', 'warn line', 'oops');
    AppLog.e('home', 'error line', StateError('bad'));
    final levels = AppLog.recent.map((r) => r.level).toList();
    expect(levels, [LogLevel.debug, LogLevel.info, LogLevel.warning, LogLevel.error]);
    expect(AppLog.recent.first.tag, 'home');
    expect(AppLog.recent[2].toString(), 'WARNING [home] warn line (oops)');
    expect(AppLog.recent[1].toString(), 'INFO [home] info line');
  });

  test('debug lines are dropped when debug logging is off', () {
    AppLog.debugEnabled = false;
    AppLog.d('home', 'hidden');
    AppLog.i('home', 'shown');
    expect(AppLog.recent.map((r) => r.message), ['shown']);
  });

  test('only the newest lines are kept', () {
    for (var n = 0; n < AppLog.maxRecent + 20; n++) {
      AppLog.i('t', 'line $n');
    }
    expect(AppLog.recent, hasLength(AppLog.maxRecent));
    expect(AppLog.recent.first.message, 'line 20');
    expect(AppLog.recent.last.message, 'line ${AppLog.maxRecent + 19}');
  });

  test('the sink gets each written line', () {
    final seen = <String>[];
    AppLog.sink = (r) => seen.add(r.message);
    AppLog.debugEnabled = false;
    AppLog.d('t', 'skipped');
    AppLog.i('t', 'one');
    AppLog.e('t', 'two');
    expect(seen, ['one', 'two']);
  });

  test('recent cannot be changed from outside', () {
    AppLog.i('t', 'x');
    expect(() => AppLog.recent.add(AppLog.recent.first), throwsUnsupportedError);
  });
}
