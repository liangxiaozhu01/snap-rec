#ifndef SNAPREC_PLATFORM_DARWIN_H
#define SNAPREC_PLATFORM_DARWIN_H

typedef struct {
	int x, y, w, h;
} SRWinRect;

void srInitTrayAndHotkeys(const void *iconBytes, int iconLen);
void srUpdateHotkeys(unsigned int shotMods, unsigned int shotCode, int shotOk,
                     unsigned int recMods, unsigned int recCode, int recOk);
void srShowRecordBorder(int x, int y, int w, int h);
void srHideRecordBorder(void);
void srSetOverlayWindowMode(int frameless, int excludeCapture);
void srSetOverlayWindowBounds(int x, int y, int w, int h);
void srForceForeground(void);
void srStopAll(void);
int  srCopyPNGClipboard(const void *bytes, int len);
int  srGetCursorPos(int *outX, int *outY);
int  srGetVisibleWindows(SRWinRect *outBuf, int maxCount, int selfPid);

unsigned int srCarbonCtrlMask(void);
unsigned int srCarbonShiftMask(void);
unsigned int srCarbonOptionMask(void);
unsigned int srCarbonCmdMask(void);

#endif
