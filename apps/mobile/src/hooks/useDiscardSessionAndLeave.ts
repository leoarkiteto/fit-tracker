import { Alert } from "react-native";
import { useNavigation } from "@react-navigation/native";

import { useWorkoutSession } from "../context/WorkoutSessionContext";

// Ações de fim da sessão compartilhadas pela tela do treino e pelo modo sessão.
// Sem o Treino (excluído durante a sessão), a tela não tem o que mostrar
// depois que a sessão acaba, então volta.
export const useDiscardSessionAndLeave = (workoutExists: boolean) => {
  const navigation = useNavigation();
  const { discardSession } = useWorkoutSession();

  const leaveIfWorkoutGone = () => {
    if (!workoutExists) navigation.goBack();
  };

  const discardAndLeave = async () => {
    try {
      await discardSession();
      leaveIfWorkoutGone();
    } catch (err) {
      Alert.alert(
        "Não foi possível descartar",
        err instanceof Error ? err.message : "Tente novamente."
      );
    }
  };

  return { discardAndLeave, leaveIfWorkoutGone };
};
