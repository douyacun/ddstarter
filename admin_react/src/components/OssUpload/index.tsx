import {message, Upload} from "antd";
import {getOssStsToken} from "@/services/common/common";
import {useEffect, useState} from "react";
import OSS from 'ali-oss';
import ImgCrop from 'antd-img-crop';
import {LoadingOutlined, PlusOutlined} from "@ant-design/icons";

interface OSSUploadProps {
  value?: string; // 表单自动传入的当前头像 URL
  onChange?: (url: string) => void; // 修改后通知表单更新
}

const CDN_HOST = "http://cdn.youdsp.com/"

const AvatarUpload: React.FC<OSSUploadProps> = ({value, onChange}) => {
  const [loading, setLoading] = useState(false);

  // 处理自定义上传逻辑
  const handleCustomRequest = async (options: any) => {
    const {file, onSuccess, onError} = options;
    setLoading(true);

    try {
      // 1. 调用你的 STS Token 接口 (假设名为 getSTSToken)
      const res = await getOssStsToken({"filename": file.name});
      if (!res.data) {
        return
      }
      // 2. 初始化 OSS 客户端
      const client = new OSS({
        region: 'oss-cn-shanghai', // 替换为你的区域
        accessKeyId: res.data?.accessKeyId,    // 从 stsData 获取
        accessKeySecret: res.data?.accessKeySecret,    // 从 stsData 获取
        stsToken: res.data?.securityToken,           // 从 stsData 获取
        bucket: res.data?.bucketName,
      });

      // 3. 执行上传
      // const fileName = `avatars/${Date.now()}-${file.name}`;
      const result = await client.put(res.data.key, file);

      // 4. 上传成功，调用 onChange 通知表单更新 URL
      // 注意：result.url 可能是 http 的，建议根据需求处理成 https 或相对路径
      const finalUrl = result.name;
      console.log("finalUrl", finalUrl);
      onSuccess(finalUrl);
      onChange?.(finalUrl);

      message.success('上传成功');
    } catch (error) {
      console.error('Upload Error:', error);
      onError(error);
      message.error('上传失败');
    } finally {
      setLoading(false);
    }
  };

  const uploadButton = (
    <div>
      {loading ? <LoadingOutlined/> : <PlusOutlined/>}
      <div style={{marginTop: 8}}>上传头像</div>
    </div>
  );

  return (
    <Upload
      name="avatar"
      listType="picture-circle"
      className="avatar-uploader"
      showUploadList={false}
      customRequest={handleCustomRequest}
      accept="image/*"
    >
      {value ? (
        <img src={CDN_HOST + value} alt="avatar" style={{width: '100%', borderRadius: '50%'}}/>
      ) : (
        uploadButton
      )}
    </Upload>
  )

  // <ImgCrop rotationSlider aspect={1 / 1}>
  // </ImgCrop>
}


export default AvatarUpload
