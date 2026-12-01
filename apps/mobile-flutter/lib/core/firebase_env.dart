import 'package:flutter/foundation.dart';

/// Target platform for picking the matching Firebase app registration.
enum FirebasePlatform { web, android, ios, other }

/// Per-platform Firebase app values. Each platform registered in the Firebase
/// console has its own appId (and usually its own apiKey), so a web config must
/// never be reused on Android/iOS.
@immutable
class FirebaseAppValues {
  const FirebaseAppValues({required this.apiKey, required this.appId, this.iosBundleId = ''});
  final String apiKey;
  final String appId;
  final String iosBundleId;

  bool get isComplete => apiKey.isNotEmpty && appId.isNotEmpty;
}

/// Firebase settings supplied at build time, never committed:
/// `flutter run --dart-define-from-file=firebase.local.json` (see firebase.example.json).
///
/// These values identify the project; they are not secrets, but they must be
/// restricted in Google Cloud (API key referrer/app restrictions, App Check).
@immutable
class FirebaseEnv {
  const FirebaseEnv({
    required this.projectId,
    required this.messagingSenderId,
    this.authDomain = '',
    this.storageBucket = '',
    this.measurementId = '',
    this.web = const FirebaseAppValues(apiKey: '', appId: ''),
    this.android = const FirebaseAppValues(apiKey: '', appId: ''),
    this.ios = const FirebaseAppValues(apiKey: '', appId: ''),
    this.analyticsEnabled = false,
  });

  /// Reads the compile-time `--dart-define` values.
  factory FirebaseEnv.fromEnvironment() => const FirebaseEnv(
        projectId: String.fromEnvironment('FIREBASE_PROJECT_ID'),
        messagingSenderId: String.fromEnvironment('FIREBASE_MESSAGING_SENDER_ID'),
        authDomain: String.fromEnvironment('FIREBASE_AUTH_DOMAIN'),
        storageBucket: String.fromEnvironment('FIREBASE_STORAGE_BUCKET'),
        measurementId: String.fromEnvironment('FIREBASE_MEASUREMENT_ID'),
        web: FirebaseAppValues(
          apiKey: String.fromEnvironment('FIREBASE_WEB_API_KEY'),
          appId: String.fromEnvironment('FIREBASE_WEB_APP_ID'),
        ),
        android: FirebaseAppValues(
          apiKey: String.fromEnvironment('FIREBASE_ANDROID_API_KEY'),
          appId: String.fromEnvironment('FIREBASE_ANDROID_APP_ID'),
        ),
        ios: FirebaseAppValues(
          apiKey: String.fromEnvironment('FIREBASE_IOS_API_KEY'),
          appId: String.fromEnvironment('FIREBASE_IOS_APP_ID'),
          iosBundleId: String.fromEnvironment('FIREBASE_IOS_BUNDLE_ID'),
        ),
        // Off by default: collecting analytics needs a privacy notice/consent (PDPA).
        analyticsEnabled: bool.fromEnvironment('ANALYTICS_ENABLED'),
      );

  final String projectId;
  final String messagingSenderId;
  final String authDomain;
  final String storageBucket;
  final String measurementId;
  final FirebaseAppValues web;
  final FirebaseAppValues android;
  final FirebaseAppValues ios;
  final bool analyticsEnabled;

  static FirebasePlatform currentPlatform() {
    if (kIsWeb) return FirebasePlatform.web;
    switch (defaultTargetPlatform) {
      case TargetPlatform.android:
        return FirebasePlatform.android;
      case TargetPlatform.iOS:
        return FirebasePlatform.ios;
      default:
        return FirebasePlatform.other;
    }
  }

  FirebaseAppValues? appFor(FirebasePlatform p) {
    final v = switch (p) {
      FirebasePlatform.web => web,
      FirebasePlatform.android => android,
      FirebasePlatform.ios => ios,
      FirebasePlatform.other => null,
    };
    if (v == null || !v.isComplete || projectId.isEmpty || messagingSenderId.isEmpty) return null;
    return v;
  }

  /// True when this build has a complete registration for [p].
  bool isConfiguredFor(FirebasePlatform p) => appFor(p) != null;
}
