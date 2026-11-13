//go:build darwin && !linux && !freebsd && !netbsd && !openbsd && !windows && !js

package beeep

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	notificationSender = "com.apple.Terminal"
	deliveryTimeout    = 2 * time.Second
)

var (
	cocoaOnce sync.Once
	cocoaErr  error

	notificationLock    sync.Mutex
	notificationCenter  objc.ID
	notificationTried   bool
	notificationBundled bool

	playAlertSound          func(id uint32, completion objc.Block)
	classGetInstanceMethod  func(cls objc.Class, sel objc.SEL) uintptr
	methodGetImplementation func(m uintptr) objc.IMP
	methodSetImplementation func(m uintptr, imp objc.IMP) objc.IMP
)

var (
	selNew                           = objc.RegisterName("new")
	selAlloc                         = objc.RegisterName("alloc")
	selRelease                       = objc.RegisterName("release")
	selAutorelease                   = objc.RegisterName("autorelease")
	selDrain                         = objc.RegisterName("drain")
	selStringWithUTF8String          = objc.RegisterName("stringWithUTF8String:")
	selIsEqualToString               = objc.RegisterName("isEqualToString:")
	selDataWithBytesLength           = objc.RegisterName("dataWithBytes:length:")
	selInitWithData                  = objc.RegisterName("initWithData:")
	selImageNamed                    = objc.RegisterName("imageNamed:")
	selMainBundle                    = objc.RegisterName("mainBundle")
	selBundleIdentifier              = objc.RegisterName("bundleIdentifier")
	selDefaultUserNotificationCenter = objc.RegisterName("defaultUserNotificationCenter")
	selDeliverNotification           = objc.RegisterName("deliverNotification:")
	selDeliveredNotifications        = objc.RegisterName("deliveredNotifications")
	selCount                         = objc.RegisterName("count")
	selObjectAtIndex                 = objc.RegisterName("objectAtIndex:")
	selIdentifier                    = objc.RegisterName("identifier")
	selSetIdentifier                 = objc.RegisterName("setIdentifier:")
	selSetTitle                      = objc.RegisterName("setTitle:")
	selSetInformativeText            = objc.RegisterName("setInformativeText:")
	selSetSoundName                  = objc.RegisterName("setSoundName:")
	selSetContentImage               = objc.RegisterName("setContentImage:")
	selRespondsToSelector            = objc.RegisterName("respondsToSelector:")
	selSetIdentityImage              = objc.RegisterName("set_identityImage:")
	selSetIdentityImageHasBorder     = objc.RegisterName("set_identityImageHasBorder:")
)

// Notify sends desktop notification.
// The icon can be string with a path to png file or png []byte data. Stock icon names can also be used where supported.
//
// On macOS, this uses the notification center (as Terminal outside of an app bundle) and will fall back to AppleScript with `osascript`.
func Notify(title, message string, icon any) error {
	return notify1(title, message, icon, false)
}

func notify1(title, message string, icon any, urgent bool) error {
	var data []byte
	var name string

	switch i := icon.(type) {
	case string:
		if b, err := os.ReadFile(pathAbs(i)); err == nil {
			data = b
		} else {
			name = i
		}
	case []byte:
		data = i
	default:
		return fmt.Errorf("unsupported argument: %T", icon)
	}

	err1 := deliverNotification(title, message, data, name, urgent)
	if err1 != nil {
		err2 := osascript(title, message, urgent)
		if err2 != nil {
			return fmt.Errorf("beeep: %w; osascript: %w", err1, err2)
		}
	}

	return nil
}

func loadCocoa() error {
	cocoaOnce.Do(func() {
		_, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil {
			cocoaErr = err
			return
		}

		libobjc, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil {
			cocoaErr = err
			return
		}

		audioToolbox, err := purego.Dlopen("/System/Library/Frameworks/AudioToolbox.framework/AudioToolbox", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil {
			cocoaErr = err
			return
		}

		purego.RegisterLibFunc(&playAlertSound, audioToolbox, "AudioServicesPlayAlertSoundWithCompletion")
		purego.RegisterLibFunc(&classGetInstanceMethod, libobjc, "class_getInstanceMethod")
		purego.RegisterLibFunc(&methodGetImplementation, libobjc, "method_getImplementation")
		purego.RegisterLibFunc(&methodSetImplementation, libobjc, "method_setImplementation")
	})

	return cocoaErr
}

func deliverNotification(title, message string, data []byte, name string, urgent bool) error {
	if err := loadCocoa(); err != nil {
		return err
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	notificationLock.Lock()
	defer notificationLock.Unlock()

	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(selNew)
	defer pool.Send(selDrain)

	center := defaultNotificationCenter()
	if center == 0 {
		return errors.New("notification center is not available")
	}

	identifier := nsString("beeep-" + strconv.FormatInt(time.Now().UnixNano(), 10))

	notification := objc.ID(objc.GetClass("NSUserNotification")).Send(selNew)
	defer notification.Send(selRelease)

	notification.Send(selSetIdentifier, identifier)
	notification.Send(selSetTitle, nsString(title))
	notification.Send(selSetInformativeText, nsString(message))

	if urgent {
		notification.Send(selSetSoundName, nsString("DefaultSoundName"))
	}

	if image := nsImage(data, name); image != 0 {
		if notificationBundled || !objc.Send[bool](notification, selRespondsToSelector, selSetIdentityImage) {
			notification.Send(selSetContentImage, image)
		} else {
			notification.Send(selSetIdentityImage, image)
			if objc.Send[bool](notification, selRespondsToSelector, selSetIdentityImageHasBorder) {
				notification.Send(selSetIdentityImageHasBorder, false)
			}
		}
	}

	center.Send(selDeliverNotification, notification)

	for start := time.Now(); time.Since(start) < deliveryTimeout; time.Sleep(50 * time.Millisecond) {
		if isDelivered(center, identifier) {
			return nil
		}
	}

	return errors.New("notification was not delivered")
}

func defaultNotificationCenter() objc.ID {
	if notificationTried {
		return notificationCenter
	}
	notificationTried = true

	class := objc.ID(objc.GetClass("NSUserNotificationCenter"))
	mainBundle := objc.ID(objc.GetClass("NSBundle")).Send(selMainBundle)

	if mainBundle.Send(selBundleIdentifier) != 0 {
		notificationBundled = true
		notificationCenter = class.Send(selDefaultUserNotificationCenter)

		return notificationCenter
	}

	sender := nsString(notificationSender)
	method := classGetInstanceMethod(objc.GetClass("NSBundle"), selBundleIdentifier)
	original := methodGetImplementation(method)

	methodSetImplementation(method, objc.NewIMP(func(self objc.ID, cmd objc.SEL) objc.ID {
		if self == mainBundle {
			return sender
		}
		r, _, _ := purego.SyscallN(uintptr(original), uintptr(self), uintptr(cmd))

		return objc.ID(r)
	}))

	notificationCenter = class.Send(selDefaultUserNotificationCenter)
	methodSetImplementation(method, original)

	return notificationCenter
}

func isDelivered(center, identifier objc.ID) bool {
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(selNew)
	defer pool.Send(selDrain)

	delivered := center.Send(selDeliveredNotifications)
	count := objc.Send[uint](delivered, selCount)
	for i := uint(0); i < count; i++ {
		id := delivered.Send(selObjectAtIndex, i).Send(selIdentifier)
		if id != 0 && objc.Send[bool](id, selIsEqualToString, identifier) {
			return true
		}
	}

	return false
}

func nsString(s string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(selStringWithUTF8String, s)
}

func nsImage(data []byte, name string) objc.ID {
	if len(data) > 0 {
		nsData := objc.ID(objc.GetClass("NSData")).Send(selDataWithBytesLength, unsafe.Pointer(&data[0]), uint(len(data)))

		return objc.ID(objc.GetClass("NSImage")).Send(selAlloc).Send(selInitWithData, nsData).Send(selAutorelease)
	}

	if name != "" {
		return objc.ID(objc.GetClass("NSImage")).Send(selImageNamed, nsString(name))
	}

	return 0
}

func osascript(title, message string, urgent bool) error {
	osa, err := exec.LookPath("osascript")
	if err != nil {
		return err
	}

	var script string
	if urgent {
		script = fmt.Sprintf("display notification %q with title %q sound name \"default\"", message, title)
	} else {
		script = fmt.Sprintf("display notification %q with title %q", message, title)
	}

	return exec.Command(osa, "-e", script).Run()
}
