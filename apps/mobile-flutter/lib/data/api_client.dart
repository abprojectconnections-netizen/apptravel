import 'models.dart';
import 'models_engage.dart';

/// JSON object as exchanged with the portal endpoints.
typedef Json = Map<String, Object?>;

class BookingLine {
  const BookingLine(this.listingId, this.quantity);
  final int listingId, quantity;
  Map<String, Object?> toJson() => {'listingId': listingId, 'quantity': quantity};
}

/// Single seam between UI and backend. `MockApiClient` (API_MODE=mock) and
/// `HttpApiClient` (API_MODE=http) implement the same contract (docs/api/openapi.yaml).
abstract class ApiClient {
  Future<void> login(String email, String password);
  Future<void> register({required String email, required String password, required String firstName, required String lastName});
  Future<void> logout();

  /// Signs back in from a refresh token saved by an earlier run. True when a session is active afterwards.
  Future<bool> restoreSession();
  Future<UserProfile> me();

  Future<List<Destination>> destinations();
  Future<ListingPage> listings({String? q, String? type, int? destinationId, String? cursor, int limit = 20});
  Future<ListingDetail> listing(int id);
  Future<List<Faq>> faqs();

  Future<List<BookingSummary>> bookings({String? status});
  Future<BookingDetail> booking(int id);
  Future<BookingDetail> createBooking({
    required List<BookingLine> lines,
    String? couponCode,
    DateTime? startDate,
    DateTime? endDate,
    int guests = 1,
    required String idempotencyKey,
  });
  Future<BookingDetail> cancelBooking(int id, String reason);

  Future<PaymentIntent> createIntent({required int bookingId, required String method, required String idempotencyKey});
  Future<PaymentIntent> intent(String id);
  Future<Wallet> wallet();
  Future<PaymentIntent> topUp(double amount);

  // ---- engagement (Sprint 2): settings, coupons, notifications, trips, reviews, support, community, AI ----
  Future<UserSettings> settings();
  Future<UserSettings> updateSettings(UserSettings s);

  Future<List<Coupon>> coupons();
  Future<double> applyCoupon(String code, double bookingTotal);

  Future<List<AppNotification>> notifications();
  Future<void> markNotificationRead(int id);
  Future<void> markAllNotificationsRead();

  Future<List<SavedTrip>> savedTrips();
  /// [source] `manual` allows 1..60 days (ai/community 1..14). [startDate] is `YYYY-MM-DD`.
  Future<SavedTrip> saveTrip({required String destination, required int days, required int travelers, required double budget, ItineraryResult? itinerary, String source = 'ai', String name = '', String startDate = ''});
  Future<SavedTrip> savedTrip(int id);
  Future<void> deleteTrip(int id);

  /// Adds an activity to 1-based [day]; returns the whole updated trip.
  Future<SavedTrip> addTripItem(int tripId, {required int day, required String text, String time = '', String endTime = '', String place = ''});
  Future<ItineraryJob> planItinerary(ItineraryRequest req);

  Future<List<Review>> myReviews();
  Future<Review> createReview({required int listingId, required int rating, required String comment});

  Future<List<SupportTicket>> tickets();
  Future<SupportTicket> createTicket({required String subject, required String message});

  Future<List<Post>> feed({String mode = 'all', String? destination});
  Future<LikeResult> toggleLike(int postId);
  Future<bool> toggleSave(int postId);
  Future<Post> createPost({required String type, required String destination, required String text, int? groupId});
  Future<PostDetail> postDetail(int postId);
  Future<Comment> addComment(int postId, String text);
  Future<List<Group>> groups();
  Future<Group> group(int id);

  /// Returns true when the caller is now a member.
  Future<bool> toggleGroup(int id);

  // ---- portals (partner / admin / staff) and traveler partner application ----
  /// Generic call to a path of docs/api/openapi.yaml given with its full prefix, e.g. `/partner/v1/listings`
  /// or `/v1/partners/apply`. Portal pages work with JSON maps; the server enforces the role (403 otherwise).
  Future<Json> portal(String method, String path, {Object? body, Map<String, String?> query = const {}});

  // ---- account ----
  Future<void> changePassword({required String currentPassword, required String newPassword});
  Future<void> deleteAccount();
}
