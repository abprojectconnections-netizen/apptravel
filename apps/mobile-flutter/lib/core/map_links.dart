import 'package:flutter/material.dart';
import 'package:url_launcher/url_launcher.dart';

import 'theme.dart';

/// Google Maps deep links (ported from sabai_app core/util/map_links.dart). They open the Maps app or website:
/// no API key, no embedded map.
const String _mapsBase = 'https://www.google.com/maps';

/// Google Maps accepts at most 9 waypoints between origin and destination.
const int maxMapWaypoints = 9;

Uri mapsSearchUri(String query) => Uri.parse('$_mapsBase/search/?api=1&query=${Uri.encodeComponent(query.trim())}');

/// Route through [stops] in order: the last stop is the destination, the rest are waypoints. The origin is left
/// out so Maps starts from the user's location. Null when there is no stop; stops beyond 1 destination + 9
/// waypoints are dropped from the end.
Uri? mapsRouteUri(List<String> stops, {String mode = 'driving'}) {
  final clean = stops.map((s) => s.trim()).where((s) => s.isNotEmpty).take(maxMapWaypoints + 1).toList();
  if (clean.isEmpty) return null;
  final waypoints = clean.sublist(0, clean.length - 1);
  final params = <String>[
    'api=1',
    'destination=${Uri.encodeComponent(clean.last)}',
    'travelmode=$mode',
    if (waypoints.isNotEmpty) 'waypoints=${waypoints.map(Uri.encodeComponent).join('%7C')}',
  ];
  return Uri.parse('$_mapsBase/dir/?${params.join('&')}');
}

/// Opens [uri] outside the app; shows a snackbar when nothing can handle it.
Future<void> openExternal(BuildContext context, Uri uri) async {
  final messenger = ScaffoldMessenger.of(context);
  var ok = false;
  try {
    ok = await launchUrl(uri, mode: LaunchMode.externalApplication);
  } catch (_) {
    ok = false;
  }
  if (!ok) {
    messenger
      ..hideCurrentSnackBar()
      ..showSnackBar(const SnackBar(content: Text('เปิดแผนที่ไม่สำเร็จ'), backgroundColor: TepColors.danger));
  }
}
