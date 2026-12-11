import 'package:flutter/material.dart' hide Step;

import '../model/script.dart';
import 'glass.dart';
import 'theme.dart';
import '../util/app_log.dart';

class StepRow {
  StepRow(this.step) : id = _nextId++;

  static int _nextId = 1;
  final int id;
  Step step;
}

/// Index of [index] after removing [oldIndex] and inserting at [newIndex].
///
/// [newIndex] is the index used by [ReorderableListView.onReorderItem], which
/// is already adjusted for the removed item.
int shiftAfterReorder(int index, int oldIndex, int newIndex) {
  if (index == oldIndex) return newIndex;
  var next = index;
  if (next > oldIndex) next -= 1;
  if (next >= newIndex) next += 1;
  return next;
}

String buttonLabel(String button) {
  switch (button) {
    case 'left':
      return '左鍵';
    case 'right':
      return '右鍵';
    case 'middle':
      return '中鍵';
    default:
      return button.isEmpty ? '未設定按鍵' : button;
  }
}

String templateFileName(Target target) {
  final path = target.template.trim();
  if (path.isNotEmpty) {
    final slash = path.lastIndexOf('/');
    final back = path.lastIndexOf('\\');
    final cut = slash > back ? slash : back;
    return cut >= 0 ? path.substring(cut + 1) : path;
  }
  if (target.templateB64.isNotEmpty) return '內嵌圖片';
  return '未設定模板';
}

IconData stepKindIcon(Step step) {
  switch (step.kindOrPoint) {
    case 'circle':
      return Icons.circle_outlined;
    case 'image':
      return Icons.image_outlined;
    default:
      return Icons.place_outlined;
  }
}

String stepWhere(Step step) {
  final target = step.target;
  final kind = step.kindOrPoint;
  final String place;
  if (kind == 'circle' && target != null) {
    place = '圓 (${target.cx}, ${target.cy}) r=${target.r}';
  } else if (kind == 'image' && target != null) {
    place = '模板 ${templateFileName(target)}';
  } else {
    place = '座標 (${step.x}, ${step.y})';
  }
  return '$place  ${buttonLabel(step.button)}';
}

String stepDetails(Step step) {
  final clicks = step.clicks == 0 ? '1（預設）' : '${step.clicks}';
  return '點擊 $clicks  間隔 ${step.intervalMs} ms  重複 ${step.effectiveRepeat}  按住 ${step.holdMs} ms';
}

const double kLegacyStepTileHeight = 70;

/// Step tile height on wide layouts (twice the original 70 px).
const double kStepTileHeight = kLegacyStepTileHeight * 2;

/// Step tile height on phone-width lists, so several steps fit on screen.
const double kCompactStepTileHeight = 92;

/// Lists narrower than this use [kCompactStepTileHeight].
const double kCompactStepListWidth = 560;

class StepList extends StatelessWidget {
  const StepList({
    super.key,
    required this.rows,
    required this.selected,
    required this.activeIndex,
    required this.activeRepetition,
    required this.onSelect,
    required this.onEdit,
    required this.onDelete,
    required this.onDuplicate,
    required this.onReorder,
    this.tapToEdit = false,
    this.footer,
  });

  final List<StepRow> rows;
  final int? selected;
  final int? activeIndex;
  final int activeRepetition;
  final ValueChanged<int> onSelect;
  final ValueChanged<int> onEdit;
  final ValueChanged<int> onDelete;
  final ValueChanged<int> onDuplicate;
  final void Function(int oldIndex, int newIndex) onReorder;

  /// A tap opens the editor (phones). Otherwise a tap selects the step, which
  /// 擷取座標 then updates (desktop).
  final bool tapToEdit;

  /// Shown after the last step, for example a 新增步驟 button.
  final Widget? footer;

  @override
  Widget build(BuildContext context) {
    if (rows.isEmpty) {
      final secondary = ClickSpiritColors.secondary(context);
      return ListView(
        padding: const EdgeInsets.fromLTRB(10, 24, 10, 12),
        children: [
          Icon(Icons.touch_app_rounded, size: 32, color: secondary),
          const SizedBox(height: 8),
          Text(
            '尚未加入步驟',
            textAlign: TextAlign.center,
            style: TextStyle(fontSize: 14, color: secondary, height: 1.3),
          ),
          if (footer != null) ...[const SizedBox(height: 16), footer!],
        ],
      );
    }
    return LayoutBuilder(
      builder: (context, constraints) {
        final compact = constraints.maxWidth < kCompactStepListWidth;
        return ReorderableListView.builder(
          padding: EdgeInsets.fromLTRB(compact ? 2 : 10, 4, compact ? 2 : 10, 12),
          itemCount: rows.length,
          onReorderItem: onReorder,
          buildDefaultDragHandles: false,
          footer: footer == null ? null : Padding(padding: const EdgeInsets.only(top: 4), child: footer),
          proxyDecorator: (child, index, animation) {
            return AnimatedBuilder(
              animation: animation,
              builder: (context, child) {
                final t = Curves.easeOutCubic.transform(animation.value);
                return Transform.scale(scale: 1 + (0.02 * t), child: child);
              },
              child: child,
            );
          },
          itemBuilder: (context, index) => _tile(context, index, compact),
        );
      },
    );
  }

  Widget _tile(BuildContext context, int index, bool compact) {
    final row = rows[index];
    final step = row.step;
    final active = activeIndex == index;
    final picked = selected == index;
    final secondary = ClickSpiritColors.secondary(context);
    final Color? tint;
    if (active) {
      tint = ClickSpiritColors.accent.withValues(alpha: 0.14);
    } else if (picked) {
      tint = ClickSpiritColors.accent.withValues(alpha: 0.07);
    } else {
      tint = null;
    }
    final radius = BorderRadius.circular(compact ? 22 : ClickSpiritRadius.card);
    return Padding(
      key: ValueKey(row.id),
      padding: const EdgeInsets.symmetric(vertical: 5),
      child: ReorderableDelayedDragStartListener(
        index: index,
        child: SizedBox(
          height: compact ? kCompactStepTileHeight : kStepTileHeight,
          child: DecoratedBox(
            position: DecorationPosition.foreground,
            decoration: BoxDecoration(
              borderRadius: radius,
              border: active ? Border.all(color: ClickSpiritColors.accent, width: 2) : null,
            ),
            child: GlassPanel(
              key: ValueKey('step-tile-$index'),
              radius: compact ? 22 : ClickSpiritRadius.card,
              shadow: !compact,
              tint: tint,
              padding: EdgeInsets.fromLTRB(compact ? 12 : 16, 8, 4, 8),
              child: InkWell(
                onTap: () {
                  AppLog.d('steps', '點步驟 ${index + 1}（${tapToEdit ? '編輯' : '選取'}）');
                  tapToEdit ? onEdit(index) : onSelect(index);
                },
                borderRadius: radius,
                child: Row(
                  children: [
                    _badge(index + 1, active, compact),
                    SizedBox(width: compact ? 12 : 14),
                    Expanded(
                      child: Column(
                        mainAxisAlignment: MainAxisAlignment.center,
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(
                            children: [
                              Icon(stepKindIcon(step), size: compact ? 15 : 18, color: secondary),
                              const SizedBox(width: 4),
                              Flexible(
                                child: Text(
                                  '步驟 ${index + 1}',
                                  key: ValueKey('step-title-$index'),
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: TextStyle(
                                    fontSize: compact ? 13 : 15,
                                    fontWeight: FontWeight.w600,
                                    height: 1.2,
                                    color: secondary,
                                  ),
                                ),
                              ),
                              if (active) ...[
                                const SizedBox(width: 6),
                                _repetitionBadge(activeRepetition + 1, step.effectiveRepeat),
                              ],
                            ],
                          ),
                          const SizedBox(height: 3),
                          Text(
                            stepWhere(step),
                            key: ValueKey('step-summary-$index'),
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              fontSize: compact ? 15 : 18,
                              fontWeight: FontWeight.w600,
                              letterSpacing: -0.2,
                              height: 1.25,
                              color: ClickSpiritColors.label(context),
                            ),
                          ),
                          if (!compact) ...[
                            const SizedBox(height: 4),
                            Text(
                              stepDetails(step),
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(fontSize: 13, height: 1.3, color: secondary),
                            ),
                          ],
                        ],
                      ),
                    ),
                    _menu(context, index),
                    if (!compact)
                      ReorderableDragStartListener(
                        index: index,
                        child: Padding(
                          padding: const EdgeInsets.symmetric(horizontal: 6),
                          child: Icon(
                            Icons.drag_indicator_rounded,
                            key: ValueKey('drag-$index'),
                            color: ClickSpiritColors.tertiary(context),
                          ),
                        ),
                      ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _menu(BuildContext context, int index) {
    return PopupMenuButton<String>(
      key: ValueKey('step-menu-$index'),
      tooltip: '更多動作',
      icon: Icon(Icons.more_vert_rounded, color: ClickSpiritColors.secondary(context)),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(ClickSpiritRadius.field)),
      color: ClickSpiritColors.card(context),
      onSelected: (value) {
        AppLog.d('steps', '步驟 ${index + 1} 選單：$value');
        switch (value) {
          case 'edit':
            onEdit(index);
          case 'duplicate':
            onDuplicate(index);
          case 'delete':
            onDelete(index);
        }
      },
      itemBuilder: (context) => [
        _menuItem('edit', Icons.edit_rounded, '編輯', ClickSpiritColors.label(context)),
        _menuItem('duplicate', Icons.content_copy_rounded, '複製', ClickSpiritColors.label(context)),
        _menuItem('delete', Icons.delete_outline_rounded, '刪除', ClickSpiritColors.danger),
      ],
    );
  }

  PopupMenuItem<String> _menuItem(String value, IconData icon, String label, Color color) {
    return PopupMenuItem<String>(
      value: value,
      child: Row(
        children: [
          Icon(icon, size: 20, color: color),
          const SizedBox(width: 12),
          Text(label, style: TextStyle(fontSize: 15, color: color)),
        ],
      ),
    );
  }

  Widget _badge(int number, bool active, bool compact) {
    final size = compact ? 38.0 : 44.0;
    return Container(
      width: size,
      height: size,
      alignment: Alignment.center,
      decoration: BoxDecoration(
        color: active ? ClickSpiritColors.accent : ClickSpiritColors.accent.withValues(alpha: 0.14),
        shape: BoxShape.circle,
      ),
      child: Text(
        '$number',
        style: TextStyle(
          fontSize: compact ? 16 : 18,
          fontWeight: FontWeight.w700,
          height: 1,
          color: active ? Colors.white : ClickSpiritColors.accent,
        ),
      ),
    );
  }

  Widget _repetitionBadge(int current, int total) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: BoxDecoration(
        color: ClickSpiritColors.accent,
        borderRadius: BorderRadius.circular(999),
      ),
      child: Text(
        '第 $current/$total 次',
        key: const ValueKey('running-repetition'),
        style: const TextStyle(
          color: Colors.white,
          fontSize: 11,
          fontWeight: FontWeight.w600,
          height: 1.1,
        ),
      ),
    );
  }
}
