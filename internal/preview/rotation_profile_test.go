package preview
import("image";"image/png";"image/jpeg";"testing";"os";"math";"context")
func BenchmarkRotationQuality(b *testing.B){
f,e:=os.Open("../../P1100066.JPG");if e!=nil{b.Fatal(e)};defer f.Close()
im,e:=jpeg.Decode(f);if e!=nil{b.Fatal(e)}
crop:=image.Rect(1250,1430,1900,1770)
for i,k:=range []*kernel{nil,nil,weights(2),lanczos}{
name:=[]string{"original","bilinear","catmull-rom","lanczos3"}[i]
angle:=.7;if i==0{angle=0}
reg:=RotatedRegion(im.(image.RGBA64Image),im.Bounds().Size(),crop,angle).(*rotatedRegion)
reg.kernel=k
dst:=image.NewRGBA64(reg.Bounds())
b.Run(name,func(b *testing.B){for b.Loop(){rows(context.Background(),crop.Dy(),func(y int){for x:=range crop.Dx(){dst.SetRGBA64(x,y,reg.RGBA64At(x,y))}})}})
var energy float64
for y:=1;y<crop.Dy()-1;y++{for x:=1;x<crop.Dx()-1;x++{
g:=func(x,y int)float64{return float64(dst.RGBA64At(x,y).G)/257}
energy+=math.Pow(4*g(x,y)-g(x+1,y)-g(x-1,y)-g(x,y-1)-g(x,y+1),2)
}}
b.Log(name,"Laplacian RMS",math.Sqrt(energy/float64(crop.Dx()*crop.Dy())))
out,e:=os.Create("../../rotation-comparison/"+name+".png");if e!=nil{b.Fatal(e)};png.Encode(out,dst);out.Close()
}
}
