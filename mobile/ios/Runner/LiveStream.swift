import CoreMedia
import Foundation
import LiveKit
import VideoToolbox

/// Publishes the frames the camera is already recording to a LiveKit room,
/// downscaled to at most 720p and 30 fps and encoded as H.264, which every
/// browser decodes. Recording keeps the full-quality copy; this one is only
/// for watching live, so a failure here never stops the recording.
final class LiveStream: NSObject, RoomDelegate, @unchecked Sendable {
  static let maxLongEdge = 1280
  static let maxFps = 30
  static let maxBitrate = 2_500_000

  var onState: ((String, String?) -> Void)?

  private let room = Room()
  private let lock = NSLock()
  private var capturer: BufferCapturer?
  private var transfer: VTPixelTransferSession?
  private var pool: CVPixelBufferPool?
  private var poolSize = (width: 0, height: 0)
  private var lastFrame = CMTime.invalid

  override init() {
    super.init()
    room.delegates.add(delegate: self)
  }

  func start(url: String, token: String) async {
    onState?("connecting", nil)
    do {
      try await room.connect(url: url, token: token)
      let track = await LocalVideoTrack.createBufferTrack(
        name: "camera",
        source: .camera,
        options: BufferCaptureOptions(dimensions: Dimensions(width: 1280, height: 720), fps: Self.maxFps)
      )
      lock.withLock { capturer = track.capturer as? BufferCapturer }
      _ = try await room.localParticipant.publish(
        videoTrack: track,
        options: VideoPublishOptions(
          encoding: VideoEncoding(maxBitrate: Self.maxBitrate, maxFps: Self.maxFps),
          simulcast: false,
          preferredCodec: .h264
        )
      )
      onState?("live", nil)
    } catch {
      lock.withLock { capturer = nil }
      onState?("failed", error.localizedDescription)
      await room.disconnect()
    }
  }

  func stop() async {
    lock.withLock { capturer = nil }
    await room.disconnect()
    lock.withLock {
      if let transfer { VTPixelTransferSessionInvalidate(transfer) }
      transfer = nil
      pool = nil
    }
  }

  /// Called on the camera's sample queue for every recorded frame.
  func send(_ sampleBuffer: CMSampleBuffer) {
    lock.lock()
    defer { lock.unlock() }
    guard let capturer, let source = CMSampleBufferGetImageBuffer(sampleBuffer) else { return }
    let pts = CMSampleBufferGetPresentationTimeStamp(sampleBuffer)
    let interval = CMTime(value: 1, timescale: CMTimeScale(Self.maxFps))
    // A little slack so 30 fps sources don't lose frames to timestamp jitter.
    if lastFrame.isValid, pts - lastFrame < interval - CMTime(value: 2, timescale: 1000) { return }
    lastFrame = pts
    guard let scaled = scale(source) else { return }
    capturer.capture(scaled, timeStampNs: Int64(CMTimeGetSeconds(pts) * 1_000_000_000))
  }

  /// Always copies, even when no scaling is needed, so the encoder never
  /// holds on to the capture output's own buffers and starves the recording.
  private func scale(_ source: CVPixelBuffer) -> CVPixelBuffer? {
    let width = CVPixelBufferGetWidth(source)
    let height = CVPixelBufferGetHeight(source)
    let factor = min(1, Double(Self.maxLongEdge) / Double(max(width, height)))
    let target = (width: Int(Double(width) * factor) & ~1, height: Int(Double(height) * factor) & ~1)
    if pool == nil || poolSize != target {
      var created: CVPixelBufferPool?
      CVPixelBufferPoolCreate(nil, nil, [
        kCVPixelBufferPixelFormatTypeKey as String: CVPixelBufferGetPixelFormatType(source),
        kCVPixelBufferWidthKey as String: target.width,
        kCVPixelBufferHeightKey as String: target.height,
        kCVPixelBufferIOSurfacePropertiesKey as String: [:],
      ] as CFDictionary, &created)
      pool = created
      poolSize = target
    }
    if transfer == nil {
      var session: VTPixelTransferSession?
      VTPixelTransferSessionCreate(allocator: nil, pixelTransferSessionOut: &session)
      transfer = session
    }
    guard let pool, let transfer else { return nil }
    var out: CVPixelBuffer?
    guard CVPixelBufferPoolCreatePixelBuffer(nil, pool, &out) == kCVReturnSuccess, let out,
      VTPixelTransferSessionTransferImage(transfer, from: source, to: out) == noErr
    else { return nil }
    return out
  }

  func room(_ room: Room, didUpdateConnectionState connectionState: ConnectionState, from oldConnectionState: ConnectionState) {
    switch connectionState {
    case .reconnecting:
      onState?("reconnecting", nil)
    case .connected where oldConnectionState == .reconnecting:
      onState?("live", nil)
    default:
      break
    }
  }

  func room(_ room: Room, didStartReconnectWithMode reconnectMode: ReconnectMode) {
    onState?("reconnecting", nil)
  }

  func room(_ room: Room, didCompleteReconnectWithMode reconnectMode: ReconnectMode) {
    onState?("live", nil)
  }

  func room(_ room: Room, didDisconnectWithError error: LiveKitError?) {
    guard let error else { return }
    lock.withLock { capturer = nil }
    onState?("failed", error.localizedDescription)
  }
}
