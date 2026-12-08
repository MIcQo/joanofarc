package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/rules"
)

func runRenderPose(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("render-pose", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var (
		dataDir     = fs.String("data", "", "path to the Joan of Arc install directory (defaults to JOA_DATA_DIR)")
		stage       = fs.String("stage", "S1L1", "stage name or path prefix (e.g. S1L1 or map/scenario1/S1L1)")
		poseStr     = fs.String("pose", "", "explicit pose x,y,z,hdir,vdir[,roll],dist (overrides .cm keyframe)")
		cmTrack     = fs.String("cm-track", "", "optional .cm camera track name")
		cmKey       = fs.Int("cm-key", 0, "keyframe index inside .cm camera track")
		lightStage  = fs.String("light-stage", "", "optional named light stage override (e.g. Normal_12)")
		minute      = fs.Float64("minute", 720, "in-game time of day in minutes (0..1440)")
		weatherStr  = fs.String("weather", "none", "weather lighting override: none|rain|snow|lightning")
		waterLevel  = fs.Int("water", 0, "water reflection level: 0|1|2")
		waterEMBM   = fs.Bool("embm", false, "enable EMBM bump-mapped water")
		shadowLevel = fs.Int("shadows", 2, "shadow level: 0..3")
		enableGrass = fs.Bool("grass", true, "generate dynamic grass from terrain planes")
		width       = fs.Int("width", platform.DefaultWidth, "capture width in pixels")
		height      = fs.Int("height", platform.DefaultHeight, "capture height in pixels")
		savePreview = fs.Bool("save-preview", false, "render 512x256 24-bit BMP save preview instead")
		headless    = fs.Bool("headless", false, "use software NullRenderDevice without opening an OpenGL context")
		outPath     = fs.String("out", "", "output image path (.png or .bmp)")
	)
	if err := fs.Parse(args); err != nil {
		return err
	}

	root := *dataDir
	if root == "" {
		root = os.Getenv("JOA_DATA_DIR")
	}
	if root == "" {
		return fmt.Errorf("render-pose: -data directory or JOA_DATA_DIR is required")
	}
	if *outPath == "" {
		return fmt.Errorf("render-pose: -out path is required")
	}

	weather, err := parseWeatherOverride(*weatherStr)
	if err != nil {
		return err
	}

	fsys, err := vfs.OpenDir(root)
	if err != nil {
		return fmt.Errorf("render-pose: open data dir: %w", err)
	}

	w, h := *width, *height
	if *savePreview {
		w, h = rendering.SavePreviewWidth, rendering.SavePreviewHeight
	}
	cfg := platform.WindowConfig{
		Title:  "joa-tools render-pose",
		Width:  w,
		Height: h,
		Hidden: true,
	}

	var win platform.Window
	if *headless {
		win = platform.NewHeadlessWindow(cfg)
	} else {
		win, err = platform.NewWindow(cfg)
		if err != nil {
			return fmt.Errorf("render-pose: create hidden OpenGL context (pass -headless for non-GPU tests): %w", err)
		}
	}
	defer win.Close()

	staticStage, err := rendering.LoadStaticStage(win.RenderDevice(), fsys, rendering.StaticStageOptions{
		Stage:       *stage,
		LightStage:  *lightStage,
		WaterLevel:  *waterLevel,
		WaterEMBM:   *waterEMBM,
		ShadowLevel: *shadowLevel,
		EnableGrass: *enableGrass,
	})
	if err != nil {
		return fmt.Errorf("render-pose: %w", err)
	}
	defer staticStage.Close()

	var pose rendering.Pose
	switch {
	case strings.TrimSpace(*poseStr) != "":
		pose, err = rendering.ParsePoseString(*poseStr)
		if err != nil {
			return fmt.Errorf("render-pose: %w", err)
		}
	case *cmTrack != "" || *cmKey > 0:
		pose, err = staticStage.KeyframePose(*cmTrack, *cmKey)
		if err != nil {
			return fmt.Errorf("render-pose: %w", err)
		}
	default:
		pose = staticStage.DefaultPose()
	}

	cam := rendering.NewCamera(pose, w, h)
	if *savePreview {
		bmp, err := staticStage.Scene.RenderSavePreviewBMP(cam, float32(*minute), weather, rules.Parity())
		if err != nil {
			return fmt.Errorf("render-pose: save preview: %w", err)
		}
		if dir := filepath.Dir(*outPath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
		}
		if err := os.WriteFile(*outPath, bmp, 0o644); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "captured save-preview %s (%dx%d, %d bytes, stage=%s, pose=%s)\n",
			*outPath, rendering.SavePreviewWidth, rendering.SavePreviewHeight, len(bmp), staticStage.Prefix, pose.Format())
		return nil
	}

	rgba, stats, err := staticStage.Scene.CaptureRGBA(cam, w, h, float32(*minute), weather, rules.Parity())
	if err != nil {
		return fmt.Errorf("render-pose: capture: %w", err)
	}
	if err := rendering.WriteCaptureFile(*outPath, w, h, rgba); err != nil {
		return fmt.Errorf("render-pose: write %s: %w", *outPath, err)
	}
	fmt.Fprintf(stdout, "captured %s (%dx%d, stage=%s, light=%s, props=%d, opaque=%d, grass=%d, pose=%s)\n",
		*outPath, w, h, staticStage.Prefix, stats.ActiveLightStage, staticStage.PropsLoaded,
		stats.OpaqueDraws, stats.GrassDraws, pose.Format())
	return nil
}

func parseWeatherOverride(s string) (rendering.WeatherOverride, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "none":
		return rendering.WeatherNone, nil
	case "rain":
		return rendering.WeatherRain, nil
	case "snow":
		return rendering.WeatherSnow, nil
	case "lightning":
		return rendering.WeatherLightning, nil
	default:
		return rendering.WeatherNone, fmt.Errorf("render-pose: unknown weather %q (want none|rain|snow|lightning)", s)
	}
}
