import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:click_spirit/ui/capture_dialog.dart';
import 'package:click_spirit/ui/theme.dart';
import 'package:click_spirit/util/app_log.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

Future<Uint8List> grayPng(int w, int h) async {
  final recorder = ui.PictureRecorder();
  ui.Canvas(recorder)
      .drawRect(ui.Rect.fromLTWH(0, 0, w.toDouble(), h.toDouble()), ui.Paint()..color = const ui.Color(0xFF808080));
  final picture = recorder.endRecording();
  final image = await picture.toImage(w, h);
  final data = await image.toByteData(format: ui.ImageByteFormat.png);
  image.dispose();
  picture.dispose();
  return data!.buffer.asUint8List();
}

class CaptureOutcome {
  bool done = false;
  CaptureSelection? value;
}

/// Opens the capture page and waits until the screenshot is decoded.
Future<CaptureOutcome> openCapture(
  WidgetTester tester,
  Uint8List png,
  CapturePickMode mode, {
  CaptureSelection? initial,
  bool expectImage = true,
}) async {
  tester.view.physicalSize = const Size(1200, 900);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final result = CaptureOutcome();
  await tester.pumpWidget(MaterialApp(
    theme: ClickSpiritTheme.light(),
    home: Builder(
      builder: (context) => Scaffold(
        body: Center(
          child: TextButton(
            onPressed: () async {
              result.value = await showCaptureScreen(context, png, mode, initial: initial);
              result.done = true;
            },
            child: const Text('open'),
          ),
        ),
      ),
    ),
  ));
  await tester.tap(find.text('open'));
  await tester.pump();
  // Image decoding runs outside the fake clock.
  await tester.runAsync(() async {
    for (var i = 0; i < 100; i++) {
      await Future<void>.delayed(const Duration(milliseconds: 10));
      if (!expectImage) continue;
      if (find.byType(CircularProgressIndicator).evaluate().isEmpty) break;
      await tester.pump();
    }
  });
  await tester.pumpAndSettle();
  return result;
}

Finder field(int i) => find.descendant(of: find.byType(CaptureScreenPage), matching: find.byType(TextField)).at(i);

void main() {
  setUp(() {
    AppLog.clear();
    AppLog.debugEnabled = true;
  });

  testWidgets('point: typed numbers come back as the picked point', (tester) async {
    final png = (await tester.runAsync(() => grayPng(400, 300)))!;
    final r = await openCapture(tester, png, CapturePickMode.point);
    expect(find.text('點選座標'), findsOneWidget);
    await tester.enterText(field(0), '12');
    await tester.enterText(field(1), '34');
    await tester.tap(find.text('確定'));
    await tester.pumpAndSettle();
    expect(r.done, isTrue);
    expect(r.value!.mode, CapturePickMode.point);
    expect((r.value!.x, r.value!.y), (12, 34));
    expect(AppLog.recent.any((l) => l.tag == 'CaptureDialog' && l.message.contains('point 12, 34')), isTrue);
  });

  testWidgets('point: a tap on the screenshot fills the numbers', (tester) async {
    final png = (await tester.runAsync(() => grayPng(400, 300)))!;
    await openCapture(tester, png, CapturePickMode.point);
    final box =
        tester.getRect(find.descendant(of: find.byType(InteractiveViewer), matching: find.byType(CustomPaint)).first);
    await tester.tapAt(box.center);
    await tester.pump();
    final x = int.parse((tester.widget<TextField>(field(0))).controller!.text);
    final y = int.parse((tester.widget<TextField>(field(1))).controller!.text);
    expect(x, inInclusiveRange(150, 250));
    expect(y, inInclusiveRange(100, 200));
  });

  testWidgets('point: bad numbers show a message and keep the page open', (tester) async {
    final png = (await tester.runAsync(() => grayPng(40, 30)))!;
    final r = await openCapture(tester, png, CapturePickMode.point);
    await tester.enterText(field(0), '-1');
    await tester.tap(find.text('確定'));
    await tester.pumpAndSettle();
    expect(r.done, isFalse);
    expect(find.text('X、Y 必須是大於等於 0 的整數'), findsOneWidget);
    expect(AppLog.recent.any((l) => l.tag == 'CaptureDialog' && l.level == LogLevel.info), isTrue);
  });

  testWidgets('circle: the current circle is kept when confirmed', (tester) async {
    final png = (await tester.runAsync(() => grayPng(40, 30)))!;
    final r = await openCapture(tester, png, CapturePickMode.circle, initial: const CaptureSelection.circle(10, 11, 5));
    await tester.tap(find.text('確定'));
    await tester.pumpAndSettle();
    expect((r.value!.cx, r.value!.cy, r.value!.r), (10, 11, 5));
  });

  testWidgets('rect: the current rectangle shows and is kept when confirmed', (tester) async {
    final png = (await tester.runAsync(() => grayPng(40, 30)))!;
    final r = await openCapture(tester, png, CapturePickMode.rect, initial: const CaptureSelection.rect(5, 6, 7, 8));
    await tester.tap(find.text('確定'));
    await tester.pumpAndSettle();
    expect(r.done, isTrue);
    expect(r.value, isNotNull);
    expect((r.value!.rectX, r.value!.rectY, r.value!.rectW, r.value!.rectH), (5, 6, 7, 8));
  });

  testWidgets('rect: zero width is refused', (tester) async {
    final png = (await tester.runAsync(() => grayPng(40, 30)))!;
    final r = await openCapture(tester, png, CapturePickMode.rect);
    await tester.tap(find.text('確定'));
    await tester.pumpAndSettle();
    expect(r.done, isFalse);
    expect(find.text('請拖曳矩形，或輸入大於 0 的寬高'), findsOneWidget);
  });

  testWidgets('a broken screenshot shows why and is logged', (tester) async {
    final r = await openCapture(tester, Uint8List.fromList([1, 2, 3]), CapturePickMode.point, expectImage: false);
    expect(find.textContaining('無法解碼截圖'), findsOneWidget);
    expect(AppLog.recent.any((l) => l.tag == 'CaptureDialog' && l.level == LogLevel.warning), isTrue);
    await tester.tap(find.text('取消'));
    await tester.pumpAndSettle();
    expect(r.done, isTrue);
    expect(r.value, isNull);
  });
}
