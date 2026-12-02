//go:build windows

package app

/*
#cgo LDFLAGS: -lmfplat -lmfuuid -lole32
#include <windows.h>
#include <objbase.h>
#include <mfapi.h>
#include <mfidl.h>
#include <mftransform.h>

// mygo_has_hevc_decoder asks Media Foundation for a decoder that takes
// HEVC and gives NV12 or P010. It looks at the registered MFTs, not at
// an Appx package: a decoder installed for the machine, such as HEVC4K,
// is a plain COM MFT and has no package directory.
static int mygo_has_hevc_decoder(void) {
	HRESULT hr = MFStartup(MF_VERSION, MFSTARTUP_LITE);
	if (FAILED(hr)) {
		return 0;
	}

	MFT_REGISTER_TYPE_INFO inputs[2] = {
		{ MFMediaType_Video, MFVideoFormat_HEVC },
		{ MFMediaType_Video, MFVideoFormat_HEVC_ES },
	};
	MFT_REGISTER_TYPE_INFO outputs[2] = {
		{ MFMediaType_Video, MFVideoFormat_NV12 },
		{ MFMediaType_Video, MFVideoFormat_P010 },
	};

	// ActivateObject loads the decoder's DLL, so a stale registration
	// does not count as a decoder that works.
	HRESULT com = CoInitializeEx(NULL, COINIT_MULTITHREADED);
	int found = 0;
	for (int i = 0; i < 2 && !found; i++) {
		for (int o = 0; o < 2 && !found; o++) {
			IMFActivate **acts = NULL;
			UINT32 count = 0;
			hr = MFTEnumEx(MFT_CATEGORY_VIDEO_DECODER, MFT_ENUM_FLAG_ALL,
				&inputs[i], &outputs[o], &acts, &count);
			if (FAILED(hr) || acts == NULL) {
				continue;
			}
			for (UINT32 k = 0; k < count; k++) {
				IMFTransform *mft = NULL;
				if (acts[k] == NULL) {
					continue;
				}
				hr = acts[k]->lpVtbl->ActivateObject(acts[k], &IID_IMFTransform, (void **)&mft);
				if (SUCCEEDED(hr) && mft != NULL) {
					found = 1;
					mft->lpVtbl->Release(mft);
					break;
				}
			}
			for (UINT32 k = 0; k < count; k++) {
				if (acts[k] != NULL) {
					acts[k]->lpVtbl->Release(acts[k]);
				}
			}
			CoTaskMemFree(acts);
		}
	}
	if (SUCCEEDED(com)) {
		CoUninitialize();
	}
	MFShutdown();
	return found;
}
*/
import "C"

func hevcMFTInstalled() bool {
	return C.mygo_has_hevc_decoder() != 0
}
