import { CategoryLandingPage } from "@components/navigation/CategoryLandingPage";
import { useLanguage } from "@lite-nas/language";
import AppsRoundedIcon from "@mui/icons-material/AppsRounded";
import ImageRoundedIcon from "@mui/icons-material/ImageRounded";
import LanRoundedIcon from "@mui/icons-material/LanRounded";
import RouterOutlinedIcon from "@mui/icons-material/RouterOutlined";
import type { ReactElement } from "react";

/** Landing page for Docker inventory routes. */
export const ContainersLandingPage = (): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <CategoryLandingPage
      cards={[
        {
          description: getLabel("docker.containersDescription"),
          icon: <AppsRoundedIcon />,
          path: "/containers/containers",
          title: getLabel("docker.containers"),
        },
        {
          description: getLabel("docker.imagesDescription"),
          icon: <ImageRoundedIcon />,
          path: "/containers/images",
          title: getLabel("docker.images"),
        },
        {
          description: getLabel("docker.networksDescription"),
          icon: <LanRoundedIcon />,
          path: "/containers/networks",
          title: getLabel("docker.networks"),
        },
        {
          description: getLabel("docker.topologyDescription"),
          icon: <RouterOutlinedIcon />,
          path: "/containers/topology",
          title: getLabel("docker.topology"),
        },
      ]}
      overline={getLabel("docker.title")}
      summary={getLabel("docker.summary")}
      title={getLabel("docker.title")}
    />
  );
};
