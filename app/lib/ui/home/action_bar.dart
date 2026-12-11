import 'package:flutter/material.dart';

import '../theme.dart';
import '../../util/app_log.dart';

/// Bottom bar of the phone home page: a big 開始/停止 pill, a round record
/// toggle and a ⋯ button for less common actions.
class ActionBar extends StatelessWidget {
  const ActionBar({
    super.key,
    required this.running,
    required this.recording,
    required this.busy,
    required this.onStart,
    required this.onStop,
    required this.onToggleRecord,
    required this.onMore,
  });

  final bool running;
  final bool recording;

  /// Something else (a recording) is going on, so 開始 is off.
  final bool busy;
  final VoidCallback onStart;
  final VoidCallback onStop;
  final VoidCallback onToggleRecord;
  final VoidCallback onMore;

  @override
  Widget build(BuildContext context) {
    final startEnabled = running || !busy;
    final startColor = running ? ClickSpiritColors.danger : ClickSpiritColors.accent;
    final recordEnabled = recording || (!busy && !running);
    return Container(
      padding: const EdgeInsets.all(8),
      decoration: ShapeDecoration(
        color: ClickSpiritColors.card(context).withValues(alpha: 0.96),
        shape: const StadiumBorder(),
        shadows: [
          BoxShadow(
            color: ClickSpiritColors.accent.withValues(alpha: 0.18),
            blurRadius: 24,
            offset: const Offset(0, 8),
          ),
        ],
      ),
      child: Row(
        children: [
          Expanded(
            child: Opacity(
              opacity: startEnabled ? 1 : 0.45,
              child: Material(
                key: const Key('action-start'),
                color: startColor,
                shape: const StadiumBorder(),
                clipBehavior: Clip.antiAlias,
                child: InkWell(
                  onTap: startEnabled
                      ? () {
                          AppLog.d('actions', running ? '按停止' : '按開始');
                          running ? onStop() : onStart();
                        }
                      : null,
                  child: SizedBox(
                    height: 56,
                    child: Row(
                      mainAxisAlignment: MainAxisAlignment.center,
                      children: [
                        Icon(running ? Icons.stop_rounded : Icons.play_arrow_rounded, color: Colors.white, size: 28),
                        const SizedBox(width: 6),
                        Text(
                          running ? '停止' : '開始',
                          style: const TextStyle(
                            color: Colors.white,
                            fontSize: 18,
                            fontWeight: FontWeight.w700,
                            letterSpacing: 1,
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ),
            ),
          ),
          const SizedBox(width: 8),
          _round(
            context,
            key: const Key('action-record'),
            tooltip: recording ? '停止錄製' : '開始錄製',
            icon: recording ? Icons.stop_rounded : Icons.fiber_manual_record_rounded,
            color: ClickSpiritColors.record,
            filled: recording,
            onTap: recordEnabled
                ? () {
                    AppLog.d('actions', recording ? '按停止錄製' : '按開始錄製');
                    onToggleRecord();
                  }
                : null,
          ),
          const SizedBox(width: 8),
          _round(
            context,
            key: const Key('action-more'),
            tooltip: '更多',
            icon: Icons.more_horiz_rounded,
            color: ClickSpiritColors.accent,
            filled: false,
            onTap: () {
              AppLog.d('actions', '按更多');
              onMore();
            },
          ),
        ],
      ),
    );
  }

  Widget _round(
    BuildContext context, {
    required Key key,
    required String tooltip,
    required IconData icon,
    required Color color,
    required bool filled,
    required VoidCallback? onTap,
  }) {
    return Tooltip(
      message: tooltip,
      child: Opacity(
        opacity: onTap == null ? 0.45 : 1,
        child: Material(
          key: key,
          color: filled ? color : color.withValues(alpha: 0.14),
          shape: const CircleBorder(),
          clipBehavior: Clip.antiAlias,
          child: InkWell(
            onTap: onTap,
            child: SizedBox(
              width: 56,
              height: 56,
              child: Icon(icon, color: filled ? Colors.white : color, size: 26),
            ),
          ),
        ),
      ),
    );
  }
}
