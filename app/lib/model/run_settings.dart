import '../util/app_log.dart';

const _tag = 'RunSettings';

/// Longest press, same as core.MaxHoldMs in Go (Android cannot do longer).
const int maxHoldMs = 60000;

/// Longest start delay in seconds, same as the Go check.
const int maxStartDelaySec = 3600;

/// Checks that [text] is a whole number between [min] and [max].
/// Returns a message naming [label], or null when the value is fine.
/// Blank or non-numbers used to turn into 0, which made "repeat" mean
/// "forever" and the interval 0 ms.
String? checkWholeNumber(String label, String text, {int min = 0, int? max}) {
  final trimmed = text.trim();
  String? problem;
  if (trimmed.isEmpty) {
    problem = '$label 不能空白，請填 $min 以上的整數';
  } else {
    final value = int.tryParse(trimmed);
    if (value == null) {
      problem = '$label 要填整數，現在是「$trimmed」';
    } else if (value < min) {
      problem = '$label 不能小於 $min';
    } else if (max != null && value > max) {
      problem = '$label 不能大於 $max';
    }
  }
  if (problem != null) AppLog.d(_tag, '欄位檢查不通過：$problem');
  return problem;
}

/// Checks the run settings fields on the home page before a run or a save.
/// Returns the first problem, or null.
String? checkRunSettings({
  required String repeat,
  required String defaultInterval,
  required String loopInterval,
  required String startDelay,
}) {
  final problem = checkWholeNumber('重複次數', repeat) ??
      checkWholeNumber('預設間隔', defaultInterval) ??
      checkWholeNumber('迴圈間隔', loopInterval) ??
      checkWholeNumber('開始前等待秒數', startDelay, max: maxStartDelaySec);
  if (problem != null) {
    AppLog.w(_tag, '設定有誤，不開始：$problem');
  }
  return problem;
}
