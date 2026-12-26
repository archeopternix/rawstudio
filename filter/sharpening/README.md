# Sharpening

The `sharpen` adjustment uses the Gaussian unsharp mask in go-photofilters. It starts disabled.

Enable **Auto** to estimate sharpening from detail and noise. The filter can skip low-confidence images. Turn Auto off to disable sharpening.

Moving a slider switches to manual mode and preserves the other slider values. Zero amount disables sharpening. Increase threshold to avoid emphasizing grain. Lower halo limit to constrain light and dark fringes. For output sharpening, apply this filter last so the radius refers to final output pixels.
