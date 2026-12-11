import 'dart:io';
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:click_spirit/ui/png_crop.dart';
import 'package:click_spirit/util/app_log.dart';
import 'package:flutter_test/flutter_test.dart';

/// A [w]x[h] PNG: red on the left half, blue on the right half.
Future<Uint8List> twoColorPng(int w, int h) async {
  final recorder = ui.PictureRecorder();
  final canvas = ui.Canvas(recorder);
  canvas.drawRect(ui.Rect.fromLTWH(0, 0, w / 2, h.toDouble()), ui.Paint()..color = const ui.Color(0xFFFF0000));
  canvas.drawRect(ui.Rect.fromLTWH(w / 2, 0, w / 2, h.toDouble()), ui.Paint()..color = const ui.Color(0xFF0000FF));
  final picture = recorder.endRecording();
  final image = await picture.toImage(w, h);
  final data = await image.toByteData(format: ui.ImageByteFormat.png);
  image.dispose();
  picture.dispose();
  return data!.buffer.asUint8List();
}

Future<(int, int, List<int>)> decode(Uint8List png) async {
  final codec = await ui.instantiateImageCodec(png);
  final frame = await codec.getNextFrame();
  final img = frame.image;
  final rgba = await img.toByteData(format: ui.ImageByteFormat.rawRgba);
  final out = (img.width, img.height, rgba!.buffer.asUint8List().sublist(0, 4));
  img.dispose();
  codec.dispose();
  return out;
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() {
    AppLog.clear();
    AppLog.debugEnabled = true;
  });

  test('crops the asked rectangle', () async {
    final png = await twoColorPng(8, 4);
    final out = await cropPng(png, x: 4, y: 1, w: 3, h: 2);
    final (w, h, first) = await decode(out);
    expect((w, h), (3, 2));
    expect(first, [0, 0, 255, 255], reason: 'right half is blue');
    expect(AppLog.recent.any((r) => r.tag == 'PngCrop' && r.level == LogLevel.debug), isTrue);
  });

  test('a rectangle past the edge is cut to the picture and logged', () async {
    final png = await twoColorPng(8, 4);
    final out = await cropPng(png, x: 6, y: -3, w: 50, h: 50);
    final (w, h, first) = await decode(out);
    expect((w, h), (2, 4));
    expect(first, [0, 0, 255, 255]);
    expect(AppLog.recent.any((r) => r.level == LogLevel.warning && r.message.contains('cut')), isTrue);
  });

  test('an empty rectangle is refused', () async {
    final png = await twoColorPng(4, 4);
    await expectLater(cropPng(png, x: 0, y: 0, w: 0, h: 2), throwsA(isA<StateError>()));
    expect(AppLog.recent.any((r) => r.level == LogLevel.warning && r.tag == 'PngCrop'), isTrue);
  });

  test('bytes that are not a picture are refused and logged', () async {
    await expectLater(cropPng(Uint8List.fromList([1, 2, 3, 4]), x: 0, y: 0, w: 1, h: 1), throwsA(anything));
    expect(AppLog.recent.any((r) => r.level == LogLevel.warning && r.tag == 'PngCrop'), isTrue);
  });

  test('saveTemplatePng writes under templates and logs the path', () async {
    final root = await Directory.systemTemp.createTemp('cs_tpl');
    addTearDown(() => root.delete(recursive: true));
    final png = await twoColorPng(2, 2);
    final path = await saveTemplatePng(png, root: root);
    expect(path, startsWith('${root.path}/templates/template_'));
    expect(await File(path).readAsBytes(), png);
    expect(AppLog.recent.any((r) => r.level == LogLevel.info && r.message.contains(path)), isTrue);
  });
}
