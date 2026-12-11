import 'dart:convert';
import 'dart:io';

import 'package:click_spirit/engine/channel_click_engine.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  const channel = MethodChannel('click_spirit/engine');
  late Directory tmp;
  late List<MethodCall> calls;

  setUp(() {
    tmp = Directory.systemTemp.createTempSync('cs_channel_');
    calls = [];
  });

  tearDown(() {
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, null);
    tmp.deleteSync(recursive: true);
  });

  void mock(Future<Object?> Function(MethodCall call) handler) {
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, (call) {
      calls.add(call);
      return handler(call);
    });
  }

  test('captureScreen asks the native side and returns its message', () async {
    mock((call) async => call.method == 'captureScreen' ? '截圖需要 Android 11 以上' : null);
    final engine = ChannelClickEngine(tempDir: () async => tmp);
    expect(await engine.captureScreen('/x.png'), '截圖需要 Android 11 以上');
    expect(calls.single.method, 'captureScreen');
    expect((calls.single.arguments as Map)['path'], '/x.png');
  });

  test('測試比對 takes a screenshot first and sends it with the template', () async {
    final template = File('${tmp.path}/t.png')..writeAsBytesSync([1, 2, 3]);
    final screen = Uint8List.fromList([9, 8, 7, 6]);
    mock((call) async {
      final args = Map<String, Object?>.from(call.arguments as Map);
      switch (call.method) {
        case 'captureScreen':
          File(args['path']! as String).writeAsBytesSync(screen);
          return '';
        case 'matchImage':
          expect(args['screen'], screen);
          expect(args['template'], [1, 2, 3]);
          expect(args['threshold'], 0.8);
          return '{"found":true,"x":5,"y":6,"score":0.95,"error":""}';
      }
      return null;
    });
    final engine = ChannelClickEngine(tempDir: () async => tmp);
    final raw = await engine.matchImage(template.path, 0.8);
    expect(jsonDecode(raw)['found'], true);
    expect(calls.map((c) => c.method), ['captureScreen', 'matchImage']);
    // The temporary screenshot is cleaned up.
    expect(tmp.listSync().whereType<File>().map((f) => f.path), [template.path]);
  });

  test('測試比對 reports a failed screenshot without matching', () async {
    final template = File('${tmp.path}/t.png')..writeAsBytesSync([1]);
    mock((call) async => call.method == 'captureScreen' ? '請先在設定中啟用點擊精靈的無障礙服務（截圖需要它）' : null);
    final engine = ChannelClickEngine(tempDir: () async => tmp);
    final hit = jsonDecode(await engine.matchImage(template.path, 0.9));
    expect(hit['found'], false);
    expect(hit['error'], contains('無障礙服務'));
    expect(calls.map((c) => c.method), ['captureScreen']);
  });
}
