import { Muxer, ArrayBufferTarget } from 'mp4-muxer';

/**
 * RegionRecorder receives raw RGBA frames over a local loopback WebSocket from Go
 * and encodes them into an MP4 (H.264 via WebCodecs + mp4-muxer), with an automatic
 * MediaRecorder fallback if WebCodecs H.264 is unavailable.
 */
export class RegionRecorder {
  constructor({ serverPort, region, fps = 24, quality = 'high', onTick }) {
    this.serverPort = serverPort;
    this.x = region.x;
    this.y = region.y;
    // H.264 requires even dimensions
    this.width = region.w & ~1;
    this.height = region.h & ~1;
    this.fps = fps;
    this.bitrate = quality === 'standard' ? 2_500_000 : 6_000_000;
    this.onTick = onTick;

    this.ws = null;
    this.paused = false;
    this.stopped = false;
    this.frameCount = 0;
    this.elapsedMs = 0;
    this.timerId = null;
    this.lastTickAt = 0;

    // WebCodecs path
    this.useWebCodecs = false;
    this.muxer = null;
    this.encoder = null;

    // Fallback MediaRecorder path
    this.fallbackCanvas = null;
    this.fallbackCtx = null;
    this.mediaRecorder = null;
    this.recordedChunks = [];
    this.fallbackExt = 'webm';
  }

  async _pickH264Codec() {
    if (typeof VideoEncoder === 'undefined' || typeof VideoFrame === 'undefined') {
      return null;
    }
    const candidates = [
      'avc1.4d002a', // Main Profile Level 4.2 (supports up to 1080p60)
      'avc1.640028', // High Profile Level 4.0
      'avc1.42001f', // Baseline Level 3.1
      'avc1.42002a', // Baseline Level 4.2
    ];
    for (const codec of candidates) {
      try {
        const res = await VideoEncoder.isConfigSupported({
          codec,
          width: this.width,
          height: this.height,
          bitrate: this.bitrate,
          framerate: this.fps,
        });
        if (res.supported) return codec;
      } catch {
        // try next
      }
    }
    return null;
  }

  async start() {
    const codec = await this._pickH264Codec();

    if (codec) {
      this.useWebCodecs = true;
      this.muxer = new Muxer({
        target: new ArrayBufferTarget(),
        video: {
          codec: 'avc',
          width: this.width,
          height: this.height,
        },
        fastStart: 'in-memory',
      });

      this.encoder = new VideoEncoder({
        output: (chunk, meta) => {
          this.muxer.addVideoChunk(chunk, meta);
        },
        error: (err) => {
          console.error('VideoEncoder error:', err);
        },
      });

      this.encoder.configure({
        codec,
        width: this.width,
        height: this.height,
        bitrate: this.bitrate,
        framerate: this.fps,
      });
    } else {
      // Fallback: Offscreen canvas + MediaRecorder
      this.useWebCodecs = false;
      this.fallbackCanvas = document.createElement('canvas');
      this.fallbackCanvas.width = this.width;
      this.fallbackCanvas.height = this.height;
      this.fallbackCtx = this.fallbackCanvas.getContext('2d');

      const stream = this.fallbackCanvas.captureStream(this.fps);
      const mimeTypes = [
        { mime: 'video/mp4;codecs=avc1', ext: 'mp4' },
        { mime: 'video/webm;codecs=vp9', ext: 'webm' },
        { mime: 'video/webm;codecs=vp8', ext: 'webm' },
        { mime: 'video/webm', ext: 'webm' },
      ];
      let chosen = { mime: '', ext: 'webm' };
      for (const m of mimeTypes) {
        if (MediaRecorder.isTypeSupported(m.mime)) {
          chosen = m;
          break;
        }
      }
      this.fallbackExt = chosen.ext;
      this.mediaRecorder = new MediaRecorder(
        stream,
        chosen.mime ? { mimeType: chosen.mime, videoBitsPerSecond: this.bitrate } : undefined
      );
      this.mediaRecorder.ondataavailable = (e) => {
        if (e.data && e.data.size > 0) this.recordedChunks.push(e.data);
      };
      this.mediaRecorder.start(500);
    }

    const expectedBytes = this.width * this.height * 4;
    const frameDurationUs = Math.round(1_000_000 / this.fps);

    const wsUrl = `ws://127.0.0.1:${this.serverPort}/ws/record?x=${this.x}&y=${this.y}&w=${this.width}&h=${this.height}&fps=${this.fps}`;
    this.ws = new WebSocket(wsUrl);
    this.ws.binaryType = 'arraybuffer';

    this.ws.onmessage = (ev) => {
      if (this.stopped || this.paused) return;
      if (!(ev.data instanceof ArrayBuffer) || ev.data.byteLength !== expectedBytes) {
        return;
      }

      if (this.useWebCodecs) {
        if (this.encoder.encodeQueueSize > 8) {
          // Drop frame under backpressure to keep memory low
          return;
        }
        const timestamp = this.frameCount * frameDurationUs;
        const frame = new VideoFrame(new Uint8Array(ev.data), {
          format: 'RGBA',
          codedWidth: this.width,
          codedHeight: this.height,
          timestamp,
          duration: frameDurationUs,
        });
        const isKey = this.frameCount % (this.fps * 2) === 0;
        this.encoder.encode(frame, { keyFrame: isKey });
        frame.close();
        this.frameCount++;
      } else {
        const imgData = new ImageData(new Uint8ClampedArray(ev.data), this.width, this.height);
        this.fallbackCtx.putImageData(imgData, 0, 0);
        this.frameCount++;
      }
    };

    this.lastTickAt = performance.now();
    this.timerId = setInterval(() => {
      if (!this.paused && !this.stopped) {
        const now = performance.now();
        this.elapsedMs += now - this.lastTickAt;
        this.lastTickAt = now;
        this.onTick?.(this.elapsedMs, this.frameCount);
      } else {
        this.lastTickAt = performance.now();
      }
    }, 200);
  }

  pause() {
    this.paused = true;
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send('pause');
    }
    if (this.mediaRecorder && this.mediaRecorder.state === 'recording') {
      this.mediaRecorder.pause();
    }
  }

  resume() {
    this.paused = false;
    this.lastTickAt = performance.now();
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send('resume');
    }
    if (this.mediaRecorder && this.mediaRecorder.state === 'paused') {
      this.mediaRecorder.resume();
    }
  }

  async stopAndSave() {
    this.stopped = true;
    clearInterval(this.timerId);

    if (this.ws) {
      try {
        if (this.ws.readyState === WebSocket.OPEN) {
          this.ws.send('stop');
        }
        this.ws.close();
      } catch {
        // ignore
      }
    }

    let blob;
    let ext = 'mp4';

    if (this.useWebCodecs) {
      await this.encoder.flush();
      this.encoder.close();
      this.muxer.finalize();
      const { buffer } = this.muxer.target;
      blob = new Blob([buffer], { type: 'video/mp4' });
      ext = 'mp4';
    } else {
      ext = this.fallbackExt;
      blob = await new Promise((resolve) => {
        this.mediaRecorder.onstop = () => {
          resolve(new Blob(this.recordedChunks, { type: `video/${ext}` }));
        };
        if (this.mediaRecorder.state !== 'inactive') {
          this.mediaRecorder.stop();
        } else {
          resolve(new Blob(this.recordedChunks, { type: `video/${ext}` }));
        }
      });
    }

    const res = await fetch(`http://127.0.0.1:${this.serverPort}/api/save-video?ext=${ext}`, {
      method: 'POST',
      body: blob,
    });
    if (!res.ok) {
      throw new Error(await res.text());
    }
    return await res.json();
  }
}
