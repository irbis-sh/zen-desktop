import { createLogger } from './helpers/logger';

const logger = createLogger('nowebrtc');

export function nowebrtc(): void {
  if (!window.RTCPeerConnection) {
    return;
  }

  const noop = () => {};

  class RTCPeerConnectionStub {
    constructor(cfg?: RTCConfiguration) {
      logger.log('Document tried to create an RTCPeerConnection with config:', cfg);
    }

    close() {}

    createDataChannel() {
      return { close: noop, send: noop };
    }

    // Return Promises so pages that use await or .then() don't break.
    createOffer() {
      return Promise.resolve();
    }

    setRemoteDescription() {
      return Promise.resolve();
    }

    get [Symbol.toStringTag]() {
      return 'RTCPeerConnection';
    }
  }

  const old = window.RTCPeerConnection;
  window.RTCPeerConnection = RTCPeerConnectionStub as unknown as typeof window.RTCPeerConnection;
  if (old.prototype) {
    old.prototype.createDataChannel = () =>
      ({
        close: noop,
        send: noop,
      }) as unknown as RTCDataChannel;
  }
}
