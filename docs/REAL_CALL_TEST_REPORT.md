# 鐪熷疄閫氳瘽鑱旇皟鎶ュ憡

鏃堕棿: 2026-06-04 00:07:46

宸ュ叿: sipcall (SIP/diago), webrtccall (WebRTC/pion), not unit tests.

| 鍦烘櫙 | 缁撴灉 | 璇存槑 |
|------|------|------|
| SIP audio bridge (alice->bob) | PASS | dial exit 0, bob media_rx ok=True |
| WebRTC wait + SIP (webrtc:alice) | PASS | sip=True ice=True video=True audio_pkts=True |
| WebRTC call -> SIP bob | PASS | call_id=f2a86e30-3ce7-4eb9-a2dc-ec3a19bf0174 ice=new video=true media: ICE connected (ice=connected conn=connected) media_rx audio_pkts=692 audio_energy=16782271 video_pkts=0 ok=false hangup OK |

姹囨€? 3 passed, 0 failed.

澶嶇幇: powershell -File scripts/run-real-call-tests.ps1 (openswitch must be running)