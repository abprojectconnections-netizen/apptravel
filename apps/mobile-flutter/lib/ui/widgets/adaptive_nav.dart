import 'package:flutter/material.dart';

import '../../core/responsive.dart';
import '../../core/theme.dart';
import 'brand.dart';

/// One main-menu entry. [selectedIcon] defaults to [icon].
class TepNavItem {
  const TepNavItem(this.label, this.icon, [IconData? selectedIcon]) : selectedIcon = selectedIcon ?? icon;
  final String label;
  final IconData icon, selectedIcon;
}

/// The single main-menu layout used by every shell (traveler app and all back-office portals):
/// a bottom [NavigationBar] on phones, a [NavigationRail] with the TEP mark on tablets/desktop
/// (>= [TepBreakpoints.medium]); extended rail with labels from [TepBreakpoints.expanded].
/// Colours and label styles come from the theme (TepTheme), so both menus look the same.
class TepAdaptiveNav extends StatelessWidget {
  const TepAdaptiveNav({
    super.key,
    required this.items,
    required this.selectedIndex,
    required this.onSelected,
    required this.body,
    this.appBar,
    this.floatingActionButton,
    this.navKey,
    this.railKey,
    this.maxContentWidth = 1200,
  });

  final List<TepNavItem> items;
  final int selectedIndex;
  final ValueChanged<int> onSelected;
  final Widget body;
  final PreferredSizeWidget? appBar;
  final Widget? floatingActionButton;

  /// Key of the menu widget on phones (and on wide screens too unless [railKey] is given).
  final Key? navKey;
  final Key? railKey;
  final double maxContentWidth;

  @override
  Widget build(BuildContext context) {
    final useRail = TepBreakpoints.isExpanded(context);
    final extended = MediaQuery.sizeOf(context).width >= TepBreakpoints.expanded;
    return Scaffold(
      appBar: appBar,
      floatingActionButton: floatingActionButton,
      body: Row(children: [
        if (useRail) ...[
          NavigationRail(
            key: railKey ?? navKey,
            selectedIndex: selectedIndex,
            onDestinationSelected: onSelected,
            extended: extended,
            minExtendedWidth: 220,
            labelType: extended ? NavigationRailLabelType.none : NavigationRailLabelType.all,
            leading: Padding(
              padding: const EdgeInsets.fromLTRB(12, 16, 12, 10),
              child: extended ? const TepBrandMark(compact: true) : const _RailMark(),
            ),
            destinations: [
              for (final d in items)
                NavigationRailDestination(icon: Icon(d.icon), selectedIcon: Icon(d.selectedIcon), label: Text(d.label)),
            ],
          ),
          const VerticalDivider(width: 1, thickness: 1, color: TepColors.line),
        ],
        Expanded(child: TepConstrainedContent(maxWidth: useRail ? maxContentWidth : double.infinity, child: body)),
      ]),
      bottomNavigationBar: useRail
          ? null
          : NavigationBar(
              key: navKey,
              selectedIndex: selectedIndex,
              onDestinationSelected: onSelected,
              destinations: [
                for (final d in items) NavigationDestination(icon: Icon(d.icon), selectedIcon: Icon(d.selectedIcon), label: d.label),
              ],
            ),
    );
  }
}

class _RailMark extends StatelessWidget {
  const _RailMark();
  @override
  Widget build(BuildContext context) => Container(
        width: 44,
        height: 44,
        alignment: Alignment.center,
        decoration: BoxDecoration(color: TepColors.primaryLight, borderRadius: BorderRadius.circular(TepRadius.md)),
        child: const Text('TEP', style: TextStyle(color: TepColors.primaryDeep, fontWeight: FontWeight.w900)),
      );
}
