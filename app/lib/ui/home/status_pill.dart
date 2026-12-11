import 'package:flutter/material.dart';

import '../theme.dart';
import '../../util/app_log.dart';

/// Rounded status line at the top of the phone home page. On Android it also
/// says whether the accessibility service is on; a tap opens its settings.
class StatusPill extends StatelessWidget {
  const StatusPill({
    super.key,
    required this.status,
    required this.color,
    this.a11y,
    this.showA11y = false,
    this.onOpenA11y,
  });

  final String status;
  final Color color;

  /// Accessibility service state; null while it is being read.
  final bool? a11y;
  final bool showA11y;
  final VoidCallback? onOpenA11y;

  @override
  Widget build(BuildContext context) {
    final secondary = ClickSpiritColors.secondary(context);
    final a11yOff = showA11y && a11y == false;
    final String? a11yText;
    if (!showA11y) {
      a11yText = null;
    } else if (a11y == null) {
      a11yText = '正在讀取無障礙服務狀態';
    } else if (a11y!) {
      a11yText = '無障礙服務已啟用';
    } else {
      a11yText = '無障礙服務未啟用，點這裡開啟';
    }
    return Material(
      color: ClickSpiritColors.card(context).withValues(alpha: 0.94),
      shape: StadiumBorder(side: BorderSide(color: color.withValues(alpha: 0.22))),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        key: const Key('status-pill'),
        onTap: showA11y && onOpenA11y != null
            ? () {
                AppLog.d('status', '點狀態列（無障礙 $a11y）');
                onOpenA11y!();
              }
            : null,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 10, 12, 10),
          child: Row(
            children: [
              Container(
                width: 10,
                height: 10,
                decoration: BoxDecoration(color: color, shape: BoxShape.circle),
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      status,
                      key: const Key('status-text'),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(fontSize: 14, fontWeight: FontWeight.w600, height: 1.3, color: color),
                    ),
                    if (a11yText != null)
                      Text(
                        a11yText,
                        key: const Key('status-a11y'),
                        style: TextStyle(
                          fontSize: 12,
                          height: 1.3,
                          color: a11yOff ? ClickSpiritColors.warning : secondary,
                          fontWeight: a11yOff ? FontWeight.w600 : FontWeight.w400,
                        ),
                      ),
                  ],
                ),
              ),
              if (a11yOff) Icon(Icons.chevron_right_rounded, color: secondary),
            ],
          ),
        ),
      ),
    );
  }
}
