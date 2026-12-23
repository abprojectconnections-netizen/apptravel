import 'package:flutter/material.dart';

import '../app_scope.dart';
import '../core/format.dart';
import '../core/theme.dart';
import '../data/models.dart';
import 'listing_detail_screen.dart';
import 'menu_screen.dart';
import 'shell.dart';
import 'widgets/common.dart';
import 'widgets/brand.dart';

class _HomeData {
  const _HomeData(this.destinations, this.featured);
  final List<Destination> destinations;
  final List<ListingSummary> featured;
}

/// Board 1.1 — greeting header, search entry, categories, destinations, recommended listings.
class HomeScreen extends StatelessWidget {
  const HomeScreen(
      {super.key, required this.onSearch, this.onTab, this.modeLabel = 'mock'});
  final void Function(SearchIntent) onSearch;

  /// Switches bottom-nav tab (used by the main-menu entries).
  final void Function(int tab)? onTab;
  final String modeLabel;

  @override
  Widget build(BuildContext context) {
    final api = AppScope.apiOf(context);
    final user = AppScope.of(context).user;
    return AsyncBody<_HomeData>(
      load: () async {
        final d = await api.destinations();
        final l = await api.listings(limit: 6);
        return _HomeData(d, l.items);
      },
      builder: (context, data, reload) => RefreshIndicator(
        onRefresh: reload,
        child: ListView(padding: EdgeInsets.zero, children: [
          Container(
            decoration: const BoxDecoration(
              color: TepColors.primary,
              borderRadius: BorderRadius.vertical(bottom: Radius.circular(28)),
            ),
            padding: EdgeInsets.fromLTRB(
                16, MediaQuery.of(context).padding.top + 12, 16, 20),
            child:
                Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Row(children: [
                CircleAvatar(
                  backgroundColor: Colors.white24,
                  child: Text(
                      (user?.firstName.isNotEmpty ?? false)
                          ? user!.firstName.characters.first
                          : '?',
                      style: const TextStyle(color: Colors.white)),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text('สวัสดี, ${user?.firstName ?? ''}',
                            style: const TextStyle(
                                color: Colors.white,
                                fontSize: 20,
                                fontWeight: FontWeight.w700)),
                        const Text('Explore Your Journey',
                            style:
                                TextStyle(color: Colors.white70, fontSize: 13)),
                      ]),
                ),
                IconButton(
                  key: const Key('home-menu'),
                  tooltip: 'เมนูหลัก',
                  icon: const Icon(Icons.apps_rounded, color: Colors.white),
                  onPressed: () => Navigator.of(context).push(
                      MaterialPageRoute<void>(
                          builder: (_) =>
                              MenuScreen(onTab: (t) => onTab?.call(t)))),
                ),
                Chip(
                    label: Text(modeLabel.toUpperCase(),
                        style: const TextStyle(fontSize: 10)),
                    visualDensity: VisualDensity.compact),
              ]),
              const SizedBox(height: 16),
              InkWell(
                key: const Key('home-search'),
                borderRadius: BorderRadius.circular(14),
                onTap: () => onSearch(const SearchIntent()),
                child: Container(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 14, vertical: 14),
                  decoration: BoxDecoration(
                      color: Colors.white,
                      borderRadius: BorderRadius.circular(14)),
                  child: const Row(children: [
                    Icon(Icons.search_rounded, color: TepColors.muted),
                    SizedBox(width: 8),
                    Expanded(
                        child: Text('ค้นหาที่พัก ร้านอาหาร ที่เที่ยว',
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(color: TepColors.muted))),
                  ]),
                ),
              ),
              const SizedBox(height: 16),
              const TepBrandMark(compact: true, onSurface: true),
            ]),
          ),
          SizedBox(
            height: 116,
            child: ListView(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.fromLTRB(12, 14, 12, 0),
              children: [
                for (final e in typeLabels.entries)
                  Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 4),
                    child: InkWell(
                      key: Key('cat-${e.key}'),
                      borderRadius: BorderRadius.circular(14),
                      onTap: () => onSearch(SearchIntent(type: e.key)),
                      child: SizedBox(
                        width: 72,
                        child:
                            Column(mainAxisSize: MainAxisSize.min, children: [
                          Container(
                            padding: const EdgeInsets.all(12),
                            decoration: BoxDecoration(
                                color: Colors.white,
                                borderRadius: BorderRadius.circular(14),
                                border: Border.all(color: TepColors.line)),
                            child:
                                Icon(typeIcon(e.key), color: TepColors.primary),
                          ),
                          const SizedBox(height: 6),
                          Text(e.value,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              textAlign: TextAlign.center,
                              style: const TextStyle(fontSize: 12)),
                        ]),
                      ),
                    ),
                  ),
              ],
            ),
          ),
          const SectionHeader('จุดหมายยอดนิยม'),
          SizedBox(
            height: 150,
            child: ListView.separated(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.symmetric(horizontal: 16),
              itemCount: data.destinations.length,
              separatorBuilder: (_, __) => const SizedBox(width: 12),
              itemBuilder: (context, i) {
                final d = data.destinations[i];
                return InkWell(
                  key: Key('dest-${d.slug}'),
                  borderRadius: BorderRadius.circular(18),
                  onTap: () => onSearch(SearchIntent(
                      destinationId: d.id, destinationName: d.name)),
                  child: Container(
                    width: 150,
                    padding: const EdgeInsets.all(14),
                    decoration: BoxDecoration(
                        gradient: TepColors.sunset(d.id),
                        borderRadius: BorderRadius.circular(18)),
                    child: Column(
                        mainAxisAlignment: MainAxisAlignment.end,
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(d.name,
                              style: const TextStyle(
                                  color: Colors.white,
                                  fontSize: 18,
                                  fontWeight: FontWeight.w800)),
                          const SizedBox(height: 2),
                          Text(d.subtitle,
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                              style: const TextStyle(
                                  color: Colors.white70, fontSize: 12)),
                        ]),
                  ),
                );
              },
            ),
          ),
          const SectionHeader('แนะนำสำหรับคุณ'),
          for (final l in data.featured)
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 10),
              child: ListingTile(l,
                  onTap: () => Navigator.of(context).push(
                      MaterialPageRoute<void>(
                          builder: (_) =>
                              ListingDetailScreen(listingId: l.id)))),
            ),
          const SizedBox(height: 16),
        ]),
      ),
    );
  }
}
