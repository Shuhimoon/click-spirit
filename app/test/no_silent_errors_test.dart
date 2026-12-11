import 'dart:io';

import 'package:click_spirit/engine/click_engine.dart';
import 'package:click_spirit/engine/ffi_click_engine.dart';
import 'package:click_spirit/model/app_settings.dart';
import 'package:click_spirit/model/script.dart';
import 'package:click_spirit/model/script_library.dart';
import 'package:click_spirit/util/app_log.dart';
import 'package:click_spirit/ui/home_page.dart';
import 'package:flutter/material.dart' hide Step;
import 'package:flutter_test/flutter_test.dart';

import 'fake_click_engine.dart';

List<LogRecord> logs(LogLevel level) => [
      for (final r in AppLog.recent)
        if (r.level == level) r
    ];

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  widgetTests();
  ffiTests();
  late Directory tmp;

  setUp(() {
    AppLog.clear();
    AppLog.debugEnabled = true;
    tmp = Directory.systemTemp.createTempSync('cs_errors_');
  });
  tearDown(() => tmp.deleteSync(recursive: true));

  group('settings file', () {
    test('a broken settings file falls back to defaults and says so', () async {
      File('${tmp.path}/settings.json').writeAsStringSync('{not json');
      final s = await FileSettingsStore(directory: tmp).load();
      expect(s.showClicks, const AppSettings().showClicks);
      expect(logs(LogLevel.warning).map((r) => r.message).join(), contains('設定'));
    });

    test('saving where it cannot write throws instead of pretending', () async {
      final blocker = File('${tmp.path}/blocker')..writeAsStringSync('x');
      final store = FileSettingsStore(directory: Directory(blocker.path));
      await expectLater(store.save(const AppSettings()), throwsA(isA<FileSystemException>()));
      expect(logs(LogLevel.error), isNotEmpty);
    });

    test('save then load keeps the values and logs at debug', () async {
      final store = FileSettingsStore(directory: tmp);
      await store.save(const AppSettings(showClicks: false));
      expect((await store.load()).showClicks, isFalse);
      expect(logs(LogLevel.debug).map((r) => r.message).join(), contains('settings.json'));
    });
  });

  group('script library', () {
    test('a broken file is skipped with a warning naming it', () async {
      final lib = FileScriptLibrary(directory: tmp);
      await lib.save(Script.sample());
      File('${tmp.path}/broken.json').writeAsStringSync('{oops');
      final list = await lib.list();
      expect(list, hasLength(1));
      expect(logs(LogLevel.warning).map((r) => r.message).join(), contains('broken.json'));
    });

    test('loading a missing script returns null with a warning', () async {
      expect(await FileScriptLibrary(directory: tmp).load('nope.json'), isNull);
      expect(logs(LogLevel.warning).map((r) => r.message).join(), contains('nope.json'));
    });

    test('deleting a missing script throws so the page can say so', () async {
      await expectLater(FileScriptLibrary(directory: tmp).delete('nope.json'), throwsA(isA<FileSystemException>()));
      expect(logs(LogLevel.error), isNotEmpty);
    });
  });

  group('engine replies', () {
    test('a recording reply that is not JSON is logged', () {
      final r = ScreenRecordingResult.parse('boom');
      expect(r.error, 'boom');
      expect(logs(LogLevel.warning), isNotEmpty);
    });

    test('a match reply that is not JSON is logged', () {
      final hit = MatchHit.parse('garbage');
      expect(hit.found, isFalse);
      expect(hit.error, 'garbage');
      expect(logs(LogLevel.warning), isNotEmpty);
    });

    test('a payload that is not JSON is logged at debug', () {
      expect(payloadError('plain text'), 'plain text');
      expect(logs(LogLevel.debug), isNotEmpty);
    });
  });
}

class _BrokenSettings extends MemorySettingsStore {
  @override
  Future<void> save(AppSettings settings) async => throw const FileSystemException('disk full');
}

class _UndeletableLibrary extends MemoryScriptLibrary {
  @override
  Future<void> delete(String id) async => throw const FileSystemException('read-only');
}

Future<void> pumpPhone(WidgetTester tester, {SettingsStore? settings, ScriptLibrary? library}) async {
  tester.view.physicalSize = const Size(360, 640);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  await tester.pumpWidget(MaterialApp(
    home: HomePage(
      engine: FakeClickEngine(),
      enableCursorCapture: false,
      enableAccessibility: false,
      settings: settings ?? MemorySettingsStore(),
      library: library ?? MemoryScriptLibrary(),
    ),
  ));
  await tester.pumpAndSettle();
}

void widgetTests() {
  testWidgets('a settings save failure is shown, not swallowed', (tester) async {
    AppLog.clear();
    await pumpPhone(tester, settings: _BrokenSettings());
    await tester.tap(find.byTooltip('設定'));
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.byKey(const Key('show-clicks-switch')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('show-clicks-switch')));
    await tester.pumpAndSettle();
    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(find.textContaining('設定沒有存起來'), findsWidgets);
  });

  testWidgets('a delete failure is shown and the script stays listed', (tester) async {
    AppLog.clear();
    final lib = _UndeletableLibrary();
    await lib.save(Script.sample());
    await pumpPhone(tester, library: lib);
    await tester.tap(find.byTooltip('腳本庫'));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('library-delete-示範腳本')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('library-row-示範腳本')), findsOneWidget);
    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(find.textContaining('無法刪除'), findsWidgets);
  });
}

void ffiTests() {
  test('engine calls are logged: debug on success, warning with the error', () {
    AppLog.clear();
    AppLog.debugEnabled = true;
    expect(logEngineCall('開始腳本', ''), '');
    expect(logEngineCall('開始腳本', 'repeat must be >= 0'), 'repeat must be >= 0');
    expect(logs(LogLevel.debug).single.message, '開始腳本：完成');
    expect(logs(LogLevel.warning).single.message, contains('repeat must be >= 0'));
  });
}
