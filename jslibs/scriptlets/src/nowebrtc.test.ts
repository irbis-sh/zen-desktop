import { afterEach, beforeEach, describe, expect, jest, test } from '@jest/globals';

import { nowebrtc } from './nowebrtc';

describe('nowebrtc', () => {
  let original: ReturnType<typeof jest.fn>;
  let log: ReturnType<typeof jest.spyOn>;

  beforeEach(() => {
    original = jest.fn();
    // @ts-ignore
    window.RTCPeerConnection = original;
    log = jest.spyOn(console, 'log').mockImplementation(() => {});
    nowebrtc();
  });

  afterEach(() => {
    // @ts-ignore
    delete window.RTCPeerConnection;
    jest.restoreAllMocks();
  });

  test('new RTCPeerConnection() returns an object without creating a real connection', () => {
    expect(new RTCPeerConnection()).toBeInstanceOf(Object);
    expect(original).not.toHaveBeenCalled();
  });

  test('common WebRTC calls do not throw', async () => {
    const pc = new RTCPeerConnection();
    const channel = pc.createDataChannel('test');
    channel.send('data');
    channel.close();
    await pc.createOffer();
    await pc.setRemoteDescription({ type: 'answer', sdp: '' });
    pc.close();
  });

  test('stub stringifies like a real RTCPeerConnection', () => {
    expect(String(new RTCPeerConnection())).toBe('[object RTCPeerConnection]');
  });

  test('logs the configuration passed by the page', () => {
    const cfg = { iceServers: [] };
    new RTCPeerConnection(cfg);

    expect(log).toHaveBeenCalledWith(expect.stringContaining('Zen (nowebrtc)'), cfg);
  });
});
