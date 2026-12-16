<script lang="ts">
export default {};
</script>
<style>
page {
  background: #f6f8f4;
  color: #153c33;
  font-size: 30rpx;
}
.screen {
  padding: 40rpx 32rpx calc(48rpx + env(safe-area-inset-bottom));
}
.sheet {
  background: white;
  border: 1px solid #dbe5df;
  border-radius: 32rpx;
  padding: 30rpx;
  margin: 28rpx 0;
}
.title {
  font-size: 46rpx;
  font-weight: 650;
  line-height: 1.45;
  display: block;
  margin: 12rpx 0;
}
.hint {
  font-size: 26rpx;
  color: #4a655d;
  line-height: 1.75;
  display: block;
}
button {
  background: #143f35;
  color: white;
  border-radius: 22rpx;
  font-size: 30rpx;
  margin: 20rpx 0 0;
  min-height: 88rpx;
  line-height: 88rpx;
}
button.alt {
  background: #e6f0e9;
  color: #19483b;
}
button[disabled] {
  background: #e4e8e7;
  color: #697973;
}
button:after {
  border: 0;
}
input,
textarea {
  box-sizing: border-box;
  background: #f1f5f2;
  padding: 20rpx;
  border-radius: 16rpx;
  width: 100%;
  margin: 16rpx 0;
}
input {
  height: 96rpx;
}
textarea {
  height: 360rpx;
  line-height: 1.6;
}
.error {
  color: #a33722;
  display: block;
  margin: 16rpx 0;
}
.result {
  white-space: pre-wrap;
  word-break: break-all;
  line-height: 1.6;
}
</style>
