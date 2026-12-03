import 'package:firebase_analytics/firebase_analytics.dart';
import 'package:firebase_core/firebase_core.dart';
import 'package:flutter/foundation.dart';

import 'firebase_env.dart';

/// App-wide analytics. Screens and flows depend on this interface only, so the
/// app runs (and tests run) without Firebase.
abstract class Analytics {
  Future<void> logEvent(String name, [Map<String, Object> params = const {}]);
  Future<void> logScreen(String screen);

  /// Pass the internal numeric user id only — never email, phone or name.
  Future<void> setUserId(String? id);
}

class NoopAnalytics implements Analytics {
  const NoopAnalytics();
  @override
  Future<void> logEvent(String name, [Map<String, Object> params = const {}]) async {}
  @override
  Future<void> logScreen(String screen) async {}
  @override
  Future<void> setUserId(String? id) async {}
}

/// Firebase-backed analytics. Failures are swallowed: analytics must never
/// break a booking or payment flow.
class FirebaseAnalyticsService implements Analytics {
  FirebaseAnalyticsService(this._fa);
  final FirebaseAnalytics _fa;

  @override
  Future<void> logEvent(String name, [Map<String, Object> params = const {}]) =>
      _guard(() => _fa.logEvent(name: name, parameters: params.isEmpty ? null : params));

  @override
  Future<void> logScreen(String screen) => _guard(() => _fa.logScreenView(screenName: screen));

  @override
  Future<void> setUserId(String? id) => _guard(() => _fa.setUserId(id: id));

  Future<void> _guard(Future<void> Function() f) async {
    try {
      await f();
    } catch (e) {
      debugPrint('analytics: $e');
    }
  }
}

/// Initializes Firebase when this build carries a registration for the current
/// platform and analytics is enabled; otherwise returns [NoopAnalytics].
Future<Analytics> initAnalytics(FirebaseEnv env, {FirebasePlatform? platform}) async {
  final p = platform ?? FirebaseEnv.currentPlatform();
  final app = env.appFor(p);
  if (!env.analyticsEnabled || app == null) return const NoopAnalytics();
  try {
    await Firebase.initializeApp(
      options: FirebaseOptions(
        apiKey: app.apiKey,
        appId: app.appId,
        messagingSenderId: env.messagingSenderId,
        projectId: env.projectId,
        authDomain: env.authDomain.isEmpty ? null : env.authDomain,
        storageBucket: env.storageBucket.isEmpty ? null : env.storageBucket,
        measurementId: env.measurementId.isEmpty ? null : env.measurementId,
        iosBundleId: app.iosBundleId.isEmpty ? null : app.iosBundleId,
      ),
    );
    final fa = FirebaseAnalytics.instance;
    await fa.setAnalyticsCollectionEnabled(true);
    return FirebaseAnalyticsService(fa);
  } catch (e) {
    debugPrint('Firebase init failed, analytics disabled: $e');
    return const NoopAnalytics();
  }
}
